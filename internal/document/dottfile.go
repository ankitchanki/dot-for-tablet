package document

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// The .dott format is dot!'s own file: one self-contained zip. (Files
// from before the rename use .ink; they are the same format and still open.)
//
//	content.xml   the notebook, in the same XML as .xopp (Xournal++)
//	assets/…      background images and annotated PDFs, so nothing breaks
//	              when the file is moved, mailed or synced
//	preview.png   the first page, so Home can show it instantly
//	chapters.json  optional authored chapter and subchapter bookmarks
//	recall.json    optional revision cards; references use stable page IDs
//	meta.json     {"app":"dot!","format":1,"pages":N}
//
// .xopp stays fully supported for Xournal++; dot! reads and writes both.

const inkFormat = 1

// Covers the worst-case JSON encoding of all bounded prompt and answer
// strings, including JSON escapes, while rejecting arbitrary ZIP expansions.
const maxRecallBytes = 3 << 20

type inkMeta struct {
	App    string `json:"app"`
	Format int    `json:"format"`
	Pages  int    `json:"pages"`
}

// IsDott reports whether path is a dot! notebook (.dott, or the older .ink).
func IsDott(path string) bool {
	ext := filepath.Ext(path)
	return strings.EqualFold(ext, ".dott") || strings.EqualFold(ext, ".ink")
}

// SaveDott writes d as a .dott zip. preview (PNG bytes) is optional.
func SaveDott(w io.Writer, d *Document, preview []byte) error {
	zw := zip.NewWriter(w)
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestSpeed)
	})
	// Embed every background file once and point the pages at the copy.
	assets := map[string]string{} // absolute path -> zip name
	used := map[string]bool{}     // unique on case-insensitive filesystems too
	pages := make([]*Page, len(d.Pages))
	for i, p := range d.Pages {
		cp := *p
		b := &cp.Background
		var src *string
		switch {
		case b.Type == "pdf" && b.PDFPath != "":
			src = &b.PDFPath
		case b.Type == "pixmap" && b.ImagePath != "":
			src = &b.ImagePath
		}
		if src != nil {
			name, ok := assets[*src]
			if !ok {
				// Preserve an extracted file's name on every subsequent save.
				// An unconditional numeric prefix used to defeat both the ZIP
				// extraction and the PDF renderer caches after each edit.
				base := filepath.Base(*src)
				name = "assets/" + base
				for i := 2; used[strings.ToLower(name)]; i++ {
					name = fmt.Sprintf("assets/%d-%s", i, base)
				}
				used[strings.ToLower(name)] = true
				if err := copyInto(zw, name, *src); err != nil {
					// Missing file: keep the original path rather than fail the save.
					name = *src
				}
				assets[*src] = name
			}
			*src = name
		}
		pages[i] = &cp
	}
	cw, err := zw.Create("content.xml")
	if err != nil {
		return err
	}
	if err := Encode(cw, &Document{Pages: pages}); err != nil {
		return err
	}
	if len(preview) > 0 {
		pw, err := zw.CreateHeader(&zip.FileHeader{Name: "preview.png", Method: zip.Store})
		if err != nil {
			return err
		}
		pw.Write(preview)
	}
	if len(d.RecallCards) != 0 {
		rw, err := zw.Create("recall.json")
		if err != nil {
			return err
		}
		if err := json.NewEncoder(rw).Encode(d.RecallCards); err != nil {
			return err
		}
	}
	if len(d.Chapters) > 0 {
		cw, err := zw.Create("chapters.json")
		if err != nil {
			return err
		}
		if err = json.NewEncoder(cw).Encode(d.Chapters); err != nil {
			return err
		}
	}

	mw, err := zw.Create("meta.json")
	if err != nil {
		return err
	}
	json.NewEncoder(mw).Encode(inkMeta{App: "dot!", Format: inkFormat, Pages: len(d.Pages)})
	return zw.Close()
}

func copyInto(zw *zip.Writer, name, src string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

// LoadDott reads a .dott file. Embedded assets are unpacked into a cache
// folder (keyed by the file's path) and the pages point there.
func LoadDott(data []byte, filePath string) (*Document, error) {
	return loadDottReader(bytes.NewReader(data), int64(len(data)), filePath)
}

// loadDottReader reads the ZIP directory and only the entries needed. In
// particular a cached PDF does not need to pass through memory on reopen.
func loadDottReader(src io.ReaderAt, size int64, filePath string) (*Document, error) {
	zr, err := zip.NewReader(src, size)
	if err != nil {
		return nil, fmt.Errorf("not an dot! file: %w", err)
	}
	var doc *Document
	for _, f := range zr.File {
		if f.Name != "content.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		doc, err = Load(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
	}
	if doc == nil {
		return nil, fmt.Errorf("not an dot! file: no content")
	}
	// Optional study data must never prevent opening the notebook.
	for _, f := range zr.File {
		if f.Name != "recall.json" || f.UncompressedSize64 > maxRecallBytes {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		doc.RecallCards = decodeRecallCards(io.LimitReader(rc, maxRecallBytes+1))
		rc.Close()
		break
	}
	for _, f := range zr.File {
		if f.Name != "chapters.json" || f.UncompressedSize64 > maxChapterBytes {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		doc.Chapters = decodeChapters(io.LimitReader(rc, maxChapterBytes+1))
		rc.Close()
		break
	}

	dir := assetDir(filePath)
	unpacked := map[string]string{}
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "assets/") || strings.Contains(f.Name, "..") {
			continue
		}
		// Distinguish a replacement PDF even when its name and length
		// stay the same. The ZIP directory already supplies its checksum.
		dst := filepath.Join(dir, fmt.Sprintf("%08x", f.CRC32), filepath.FromSlash(f.Name))
		unpacked[f.Name] = dst
		if err := extract(f, dst); err != nil {
			return nil, err
		}
	}
	for _, p := range doc.Pages {
		b := &p.Background
		for _, s := range []*string{&b.PDFPath, &b.ImagePath} {
			if strings.HasPrefix(*s, "assets/") {
				if dst, ok := unpacked[path.Clean(*s)]; ok {
					*s = dst
				} else {
					*s = filepath.Join(dir, filepath.FromSlash(path.Clean(*s)))
				}
			}
		}
	}
	return doc, nil
}

// Decode through a count bound as well as a size bound. An archive full of
// tiny entries must not allocate a giant slice in the Android reader.
func decodeRecallCards(r io.Reader) []RecallCard {
	d := json.NewDecoder(r)
	if tok, err := d.Token(); err != nil || tok != json.Delim('[') {
		return nil
	}
	var cards []RecallCard
	for n := 0; d.More(); n++ {
		var card RecallCard
		if n >= MaxRecallCards || d.Decode(&card) != nil {
			return nil
		}
		if card.Valid() {
			cards = append(cards, card)
		}
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim(']') {
		return nil
	}
	// Also let the archive reader consume EOF and verify the member CRC.
	if _, err := d.Token(); err != io.EOF {
		return nil
	}
	return cards
}

func extract(f *zip.File, dst string) error {
	if fi, err := os.Stat(dst); err == nil && fi.Size() == int64(f.UncompressedSize64) {
		return nil // already unpacked
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	// Only publish fully extracted assets: Home thumbnail workers and
	// the editor can open the same notebook concurrently.
	out, err := os.CreateTemp(filepath.Dir(dst), ".extract-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(out.Name(), dst)
}

func assetDir(filePath string) string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	h := sha1.Sum([]byte(filePath))
	return filepath.Join(base, "dot", "files", hex.EncodeToString(h[:8]))
}

// An imported archive can contain an optional preview far larger than the
// 300 × 420 cover we write. Skip that member without expanding it in Home.
const maxDottPreviewBytes = 8 << 20
const maxDottPreviewMetaBytes = 64 << 10

// DottPreview returns a .dott file's preview image and page count without
// reading the whole notebook (for Home).
func DottPreview(filePath string) (png []byte, pages int, err error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, 0, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		switch f.Name {
		case "preview.png":
			if f.UncompressedSize64 > maxDottPreviewBytes {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, 0, err
			}
			preview, err := io.ReadAll(io.LimitReader(rc, maxDottPreviewBytes+1))
			rc.Close()
			if err != nil {
				return nil, 0, err
			}
			if len(preview) <= maxDottPreviewBytes {
				png = preview
			}
		case "meta.json":
			if f.UncompressedSize64 > maxDottPreviewMetaBytes {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			var m inkMeta
			json.NewDecoder(io.LimitReader(rc, maxDottPreviewMetaBytes)).Decode(&m)
			rc.Close()
			pages = m.Pages
		}
	}
	return png, pages, nil
}

// OpenFile loads a notebook by path: .dott (or .ink), .xopp or .xoj.
func OpenFile(filePath string) (*Document, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// Sniff renamed archives without advancing the XML/gzip reader.
	var magic [4]byte
	if !IsDott(filePath) {
		if _, err := f.ReadAt(magic[:], 0); err != nil && err != io.EOF {
			return nil, err
		}
	}
	if IsDott(filePath) || string(magic[:]) == "PK\x03\x04" {
		info, err := f.Stat()
		if err != nil {
			return nil, err
		}
		return loadDottReader(f, info.Size(), filePath)
	}
	d, err := Load(f)
	if err != nil {
		return nil, err
	}
	d.ResolvePDFs(filePath)
	return d, nil
}
