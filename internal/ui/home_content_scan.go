package ui

import (
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"dot/internal/pdf"
	"gioui.org/widget"
	"golang.org/x/net/html"
)

const (
	librarySearchBytes = 4 << 20
	librarySearchLimit = 32 << 20
	librarySearchFiles = 180
	librarySearchPages = 360
)

type libraryContentEntry struct{ path, name string }
type libraryContentHit struct {
	entry   libraryContentEntry
	page    int
	snippet string
	click   widget.Clickable
}

// Explicit, bounded local scan, with no saved copy or background index.
func searchLibraryText(ctx context.Context, root, phrase string, files []libraryContentEntry) (hits []libraryContentHit, limited bool) {
	var err error
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, true
	}
	phrase = strings.ToLower(strings.Join(strings.Fields(phrase), " "))
	if phrase == "" {
		return nil, false
	}
	left := librarySearchPages
	assetBytes := int64(32 << 20)
	if len(files) > librarySearchFiles {
		limited = true
		files = files[:librarySearchFiles]
	}
	for _, entry := range files {
		if ctx.Err() != nil || len(hits) >= 36 {
			return hits, true
		}
		p, err := filepath.EvalSymlinks(entry.path)
		if err != nil || !libraryUnder(root, p) {
			limited = true
			continue
		}
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() || st.Size() > librarySearchLimit {
			limited = true
			continue
		}
		visit := func(page int, text string) bool {
			if excerpt, ok := libraryTextExcerpt(strings.Join(strings.Fields(text), " "), phrase); ok {
				hits = append(hits, libraryContentHit{entry: entry, page: page, snippet: excerpt})
				return false
			}
			return ctx.Err() == nil
		}
		switch e := strings.ToLower(filepath.Ext(p)); e {
		case ".pdf":
			if left <= 0 {
				limited = true
				continue
			}
			used, partial, err := pdf.VisitLibraryText(ctx, p, min(left, 80), visit)
			left -= used
			limited = limited || partial || err != nil
		case ".html", ".htm", ".xhtml", ".md", ".markdown", ".txt":
			f, err := os.Open(p)
			if err != nil {
				limited = true
				continue
			}
			data, err := io.ReadAll(io.LimitReader(f, librarySearchBytes+1))
			f.Close()
			if err != nil {
				limited = true
				continue
			}
			if len(data) > librarySearchBytes {
				limited = true
				data = data[:librarySearchBytes]
			}
			txt := string(data)
			if e == ".html" || e == ".htm" || e == ".xhtml" {
				txt = visibleLibraryHTML(ctx, strings.NewReader(txt))
			}
			visit(-1, txt)
		default:
			var assets []libraryPDFRef
			matches := len(hits)
			partial, err := visitLibraryNotebook(ctx, p, visit, &assets)
			limited = limited || partial || err != nil
			if len(hits) == matches && len(assets) > 0 {
				if left <= 0 || assetBytes <= 0 {
					limited = true
					continue
				}
				used, trunc := visitNotebookPDFs(ctx, p, assets, &assetBytes, min(left, 80), visit)
				left -= used
				limited = limited || trunc
			}
		}
	}
	return hits, limited
}

// Match byte offsets only in folded text. Convert to a rune offset before
// cutting the original, since a Unicode case change can alter byte width.
func libraryTextExcerpt(text, phrase string) (string, bool) {
	lower := strings.Map(unicode.ToLower, text)
	at := strings.Index(lower, phrase)
	if at < 0 {
		return "", false
	}
	point := utf8.RuneCountInString(lower[:at])
	raw := []rune(text)
	start, end := max(0, point-45), min(len(raw), point+utf8.RuneCountInString(phrase)+75)
	out := string(raw[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(raw) {
		out += "…"
	}
	return out, true
}

func visibleLibraryHTML(ctx context.Context, input io.Reader) string {
	t := html.NewTokenizer(input)
	var out strings.Builder
	var hidden []string
	for out.Len() < librarySearchBytes && ctx.Err() == nil {
		switch t.Next() {
		case html.ErrorToken:
			return out.String()
		case html.StartTagToken:
			n, _ := t.TagName()
			switch string(n) {
			case "head", "style", "script", "template", "noscript", "iframe", "object":
				hidden = append(hidden, string(n))
			}
		case html.EndTagToken:
			n, _ := t.TagName()
			if len(hidden) != 0 && string(n) == hidden[len(hidden)-1] {
				hidden = hidden[:len(hidden)-1]
			}
		case html.TextToken:
			if len(hidden) == 0 {
				out.Write(t.Text())
				out.WriteByte(' ')
			}
		}
	}
	return out.String()
}

// Read typed text directly from content.xml. Never unpack images, resolve
// PDF attachments or follow external resource paths during searches.
func visitLibraryNotebook(ctx context.Context, filePath string, visit func(int, string) bool, refs *[]libraryPDFRef) (bool, error) {
	source, packed, close, err := openLibraryNotebookXML(filePath)
	if err != nil {
		return true, err
	}
	defer close()
	bound := &io.LimitedReader{R: source, N: librarySearchBytes + 1}
	d := xml.NewDecoder(bound)
	depth, page, pageDepth, layerDepth, textDepth := 0, -1, 0, 0, 0
	hidden := false
	lastPDF := ""
	var text strings.Builder
	for ctx.Err() == nil {
		tok, err := d.Token()
		if err != nil {
			if err == io.EOF {
				return bound.N <= 0, nil
			}
			return true, err
		}
		switch e := tok.(type) {
		case xml.StartElement:
			depth++
			switch {
			case e.Name.Local == "page" && pageDepth == 0:
				page++
				pageDepth = depth
			case packed && e.Name.Local == "background" && pageDepth > 0 && depth == pageDepth+1:
				kind, file, idx := "", "", 0
				for _, attr := range e.Attr {
					switch attr.Name.Local {
					case "type":
						kind = attr.Value
					case "filename":
						file = attr.Value
					case "pageno":
						n, _ := strconv.Atoi(attr.Value)
						idx = max(0, n-1)
					}
				}
				if kind == "pdf" {
					if file != "" {
						lastPDF = file
					}
					if len(*refs) < 2400 && strings.HasPrefix(lastPDF, "assets/") &&
						path.Clean(lastPDF) == lastPDF && strings.EqualFold(path.Ext(lastPDF), ".pdf") {
						*refs = append(*refs, libraryPDFRef{lastPDF, idx, page})
					}
				}
			case e.Name.Local == "layer" && pageDepth > 0 && depth == pageDepth+1:
				hidden = false
				layerDepth = depth
				for _, a := range e.Attr {
					if a.Name.Local == "inkHidden" && a.Value == "1" {
						hidden = true
					}
				}
			case e.Name.Local == "inkReviewedTranscript" && pageDepth > 0 && depth == pageDepth+1:
				textDepth = depth
			case e.Name.Local == "text" && layerDepth > 0 && depth == layerDepth+1 && !hidden:
				textDepth = depth
			}
		case xml.CharData:
			if textDepth > 0 {
				text.Write(e)
			}
		case xml.EndElement:
			switch depth {
			case textDepth:
				textDepth = 0
				text.WriteByte(' ')
			case layerDepth:
				layerDepth = 0
				hidden = false
			case pageDepth:
				if !visit(page, text.String()) {
					return false, nil
				}
				pageDepth = 0
				text.Reset()
			}
			depth--
		}
	}
	return true, ctx.Err()
}

type libraryPDFRef struct {
	member               string
	sourcePage, notePage int
}

// Imported PDF notebooks usually contain the only reachable source PDF.
// Read just the referenced, bounded ZIP member into a short-lived private
// file. Never extract the rest of a notebook or follow absolute references.
func visitNotebookPDFs(ctx context.Context, p string, refs []libraryPDFRef, bytesLeft *int64, limit int, visit func(int, string) bool) (used int, limited bool) {
	z, err := zip.OpenReader(p)
	if err != nil {
		return 0, true
	}
	defer z.Close()
	seen := map[string]bool{}
	for _, r := range refs {
		if seen[r.member] {
			continue
		}
		if len(seen) >= 2 || *bytesLeft <= 0 || used >= limit || ctx.Err() != nil {
			return used, true
		}
		seen[r.member] = true
		var member *zip.File
		for _, f := range z.File {
			if f.Name == r.member {
				member = f
				break
			}
		}
		if member == nil || member.UncompressedSize64 > uint64(min(*bytesLeft, 16<<20)) {
			limited = true
			continue
		}
		tmp, err := copyLibrarySearchAsset(ctx, member, *bytesLeft)
		if err != nil {
			limited = true
			continue
		}
		*bytesLeft -= int64(member.UncompressedSize64)
		pages := map[int]int{}
		for _, rr := range refs {
			if rr.member == r.member {
				if _, seen := pages[rr.sourcePage]; !seen {
					pages[rr.sourcePage] = rr.notePage
				}
			}
		}
		hit := false
		n, partial, err := pdf.VisitLibraryText(ctx, tmp, limit-used, func(page int, txt string) bool {
			if note, ok := pages[page]; ok && !visit(note, txt) {
				hit = true
				return false
			}
			return ctx.Err() == nil
		})
		os.Remove(tmp)
		used += n
		limited = limited || partial || err != nil
		if hit {
			break
		}
	}
	return used, limited
}

type librarySearchContextReader struct {
	ctx  context.Context
	read io.Reader
}

func (r librarySearchContextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.read.Read(b)
}

func copyLibrarySearchAsset(ctx context.Context, member *zip.File, maxBytes int64) (string, error) {
	r, err := member.Open()
	if err != nil {
		return "", err
	}
	defer r.Close()
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	cache = filepath.Join(cache, "dot", "library-search")
	if err := os.MkdirAll(cache, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(cache, "pdf-*")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(librarySearchContextReader{ctx, r}, min(maxBytes, 16<<20)+1))
	end := f.Close()
	if err != nil || end != nil || n != int64(member.UncompressedSize64) {
		os.Remove(f.Name())
		return "", fmt.Errorf("unable to read embedded PDF within search limits")
	}
	return f.Name(), nil
}

func openLibraryNotebookXML(filePath string) (io.Reader, bool, func(), error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, false, nil, err
	}
	br := bufio.NewReader(f)
	if head, _ := br.Peek(4); string(head) == "PK\x03\x04" {
		st, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, false, nil, err
		}
		z, err := zip.NewReader(f, st.Size())
		if err != nil {
			f.Close()
			return nil, false, nil, err
		}
		for _, m := range z.File {
			if m.Name == "content.xml" {
				r, err := m.Open()
				if err != nil {
					f.Close()
					return nil, false, nil, err
				}
				return r, true, func() { r.Close(); f.Close() }, nil
			}
		}
		f.Close()
		return nil, false, nil, fmt.Errorf("no notebook text member")
	}
	if h, _ := br.Peek(2); len(h) == 2 && h[0] == 0x1f && h[1] == 0x8b {
		r, err := gzip.NewReader(br)
		if err != nil {
			f.Close()
			return nil, false, nil, err
		}
		return r, false, func() { r.Close(); f.Close() }, nil
	}
	return br, false, func() { f.Close() }, nil
}
