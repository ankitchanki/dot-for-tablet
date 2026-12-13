package document

import (
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxPreviewXML = 4 << 20

// ReadPreviewPage loads the first notebook page for a transient hover without
// extracting assets or reading optional records. Embedded assets must already
// be materialized by the standard notebook open path.
func ReadPreviewPage(root, filename string) (*Page, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var magic [4]byte
	f.ReadAt(magic[:], 0)
	var r io.Reader = f
	var zr *zip.Reader
	if string(magic[:]) == "PK\x03\x04" {
		zr, err = zip.NewReader(f, st.Size())
		if err != nil {
			return nil, err
		}
		var content *zip.File
		for _, m := range zr.File {
			if m.Name == "content.xml" {
				content = m
				break
			}
		}
		if content == nil || content.UncompressedSize64 > maxPreviewXML {
			return nil, errors.New("notebook content exceeds hover preview limits")
		}
		src, err := content.Open()
		if err != nil {
			return nil, err
		}
		defer src.Close()
		r = src
	} else if magic[0] == 0x1f && magic[1] == 0x8b {
		src, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer src.Close()
		r = src
	}
	doc, err := Load(io.LimitReader(r, maxPreviewXML))
	if err != nil {
		return nil, err
	}
	p := doc.Pages[0]
	for _, size := range []float32{p.Width, p.Height} {
		if size < 1 || size > 1e7 || math.IsNaN(float64(size)) {
			return nil, errors.New("invalid preview page geometry")
		}
	}
	doc.ResolvePDFs(filename)
	if zr != nil {
		// ResolvePDFs checks Xournal-style paths. .dott embedded paths
		// instead need a local, previously materialized archive member.
		for _, s := range []*string{&p.Background.PDFPath, &p.Background.ImagePath} {
			if !strings.HasPrefix(*s, "assets/") && !strings.HasPrefix(*s, filepath.Join(filepath.Dir(filename), "assets")+string(filepath.Separator)) {
				continue
			}
			name := *s
			if !strings.HasPrefix(name, "assets/") {
				name, _ = filepath.Rel(filepath.Dir(filename), name)
			}
			found := false
			for _, m := range zr.File {
				if m.Name == path.Clean(filepath.ToSlash(name)) && !strings.Contains(m.Name, "..") {
					*s = filepath.Join(assetDir(filename), fmt.Sprintf("%08x", m.CRC32), filepath.FromSlash(m.Name))
					if st, statErr := os.Stat(*s); statErr == nil && st.Mode().IsRegular() {
						found = true
					}
					break
				}
			}
			if !found {
				return nil, errors.New("embedded preview asset is not yet available")
			}
		}
	}
	for _, source := range []*string{&p.Background.PDFPath, &p.Background.ImagePath} {
		if *source == "" {
			continue
		}
		actual, err := filepath.EvalSymlinks(*source)
		if err != nil {
			return nil, err
		}
		belongs := func(base string) bool {
			base, err := filepath.EvalSymlinks(base)
			if err != nil {
				return false
			}
			relative, err := filepath.Rel(base, actual)
			return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
		}
		if !belongs(root) && (zr == nil || !belongs(assetDir(filename))) {
			return nil, errors.New("preview asset is outside the notebook library")
		}
		st, err := os.Stat(actual)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 128<<20 {
			return nil, errors.New("invalid preview asset")
		}
		*source = actual
	}
	return p, nil
}
