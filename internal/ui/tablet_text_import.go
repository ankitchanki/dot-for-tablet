//go:build android || tabletpreview

package ui

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/text"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/image/math/fixed"
	"golang.org/x/net/html"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/marks"
)

const maxNoteBytes = 1 << 20
const maxNotePages = 300

// Called on the picker worker. Only the returned callback touches UI state.
// A nil callback lets the existing notebook/PDF handler take the same stream.
func (a *App) importTextNote(r io.Reader, name, dir, format string) func() {
	ext := strings.ToLower(filepath.Ext(name))
	if isStyledHTMLPath(name) {
		return a.importStyledHTML(r, name, dir)
	}
	switch ext {
	case ".epub", ".docx":
		body, err := prepareBook(r, ext)
		if err != nil {
			return func() { a.notify("Couldn't open book: " + err.Error()) }
		}
		path, err := saveStyledHTML(body, dir, name)
		if err != nil {
			return func() { a.notify("Couldn't keep a local reading copy.") }
		}
		markErr := marks.SetSourceKind(path, strings.ToUpper(strings.TrimPrefix(ext, ".")))
		return func() { a.marked(markErr); a.openStyledHTML(path, nil) }
	case ".md", ".markdown", ".txt":
	default:
		return nil
	}
	d, err := parseTextNote(r, ext == ".md" || ext == ".markdown", ext == ".txt")
	if err != nil {
		return func() { a.notify("Couldn't import: " + err.Error()) }
	}
	path, err := saveTextNote(d, dir, name, format)
	if err != nil {
		return func() { a.notify("Couldn't save imported notebook: " + err.Error()) }
	}

	kind := "MD"
	if ext == ".txt" {
		kind = "TXT"
	}
	markErr := marks.SetSourceKind(path, kind)
	return func() {
		a.marked(markErr)
		a.switchToImport(func() {
			a.setDocument(d, path)
			a.home = false
		})
	}
}

// A shared file can arrive while a notebook is being edited. Never encode
// the old notebook on the frame loop, or replace it after a failed/stale save.
func (a *App) switchToImport(show func()) {
	switchNow := func() {
		a.settingsUI.over, a.penDock.guide = false, false
		show()
	}
	if a.homeUI.saving || a.loading != "" {
		a.notify("Finish the current operation before switching files.")
		return
	}
	a.cv.FinishText()
	if !a.doc.Dirty {
		switchNow()
		return
	}
	if a.saving[filepath.Clean(a.path)] || a.path == "" && len(a.saving) > 0 {
		a.notify("Finish saving this notebook before switching files.")
		return
	}
	doc, path := a.doc, a.savePath()
	snap, save := doc.Snapshot(), reserveNotebookSave(path)
	a.loading = "shared document"
	a.async(func() func() {
		err := save(snap)
		return func() {
			a.loading = ""
			if a.doc != doc || err == errSaveSuperseded || (!doc.Dirty && doc.Edits != snap.Edits) {
				return
			}
			a.savedUpTo(path, err, "", snap.Edits)
			if err != nil {
				return
			}
			if doc.Dirty {
				a.notify("Notebook changed while saving. Try opening the file again.")
				return
			}
			switchNow()
		}
	})
}

// Import creates a new notebook, never an alias to the provider's source.
// O_EXCL also covers simultaneous imports and existing links.
func saveTextNote(d *document.Document, dir, name, format string) (string, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	data, err := encodeDoc(d, "note"+format)
	if err != nil {
		return "", err
	}
	stem := safeImportStem(name)
	for i := 1; i <= 999; i++ {
		label := stem
		if i > 1 {
			label = fmt.Sprintf("%s %d", stem, i)
		}
		path := filepath.Join(dir, label+format)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if err = errors.Join(err, f.Close()); err != nil {
			os.Remove(path)
			return "", err
		}
		return path, nil
	}
	return "", errors.New("too many notebooks with that name")
}

func safeImportStem(name string) string {
	name = filepath.Base(name)
	stem := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\\' || unicode.In(r, unicode.Cf) {
			return '_'
		}
		return r
	}, strings.TrimSuffix(name, filepath.Ext(name)))
	stem = strings.Trim(stem, ". ")
	if len(stem) > 180 {
		stem = strings.ToValidUTF8(stem[:180], "")
	}
	if stem == "" {
		stem = "Imported notes"
	}
	return stem
}

type noteBlock struct {
	body    string
	heading int
	code    bool
}

func readTextNote(r io.Reader, md bool) (*document.Document, error) {
	return parseTextNote(r, md, false)
}

func parseTextNote(r io.Reader, md, plain bool) (*document.Document, error) {
	src, err := io.ReadAll(io.LimitReader(r, maxNoteBytes+1))
	if err != nil {
		return nil, err
	}
	if len(src) > maxNoteBytes {
		return nil, errors.New("file exceeds 1 MiB")
	}
	src = bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	bad := func(r rune) bool { return r < 32 && r != '\n' && r != '\r' && r != '\t' || r == 0xfffe || r == 0xffff }
	if !utf8.Valid(src) || bytes.IndexFunc(src, bad) >= 0 || bytes.HasPrefix(src, []byte("%PDF-")) {
		return nil, errors.New("choose UTF-8 text, Markdown or HTML")
	}
	src = bytes.ReplaceAll(bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
	if plain {
		if len(bytes.TrimSpace(src)) == 0 {
			return nil, errors.New("no readable text found")
		}
		// Don't treat '<' or Markdown punctuation in a TXT file as markup.
		return paginateText([]noteBlock{{body: string(src)}})
	}
	if md {
		var out bytes.Buffer
		m := goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough))
		if err := m.Convert(src, &out); err != nil {
			return nil, err
		}
		src = out.Bytes()
	}
	// Static DOM only. No WebView, JS, file access, link handling or fetch.
	root, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return nil, errors.New("invalid or excessively nested HTML")
	}
	blocks := noteBlocks(root)
	if len(blocks) == 0 {
		return nil, errors.New("no readable text found")
	}
	return paginateText(blocks)
}

// Preserve paragraph boundaries, heading levels, list markers, code and
// explicit breaks. Adjacent inline nodes don't introduce artificial spaces.
func noteBlocks(root *html.Node) []noteBlock {
	var out []noteBlock
	var b strings.Builder
	var heading int
	var code, space bool
	flush := func() {
		s := b.String()
		if code {
			s = strings.TrimSuffix(s, "\n")
		} else {
			s = strings.TrimSpace(s)
		}
		if strings.TrimSpace(s) != "" {
			out = append(out, noteBlock{s, heading, code})
		}
		b.Reset()
		space = false
	}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			if code {
				b.WriteString(strings.ReplaceAll(n.Data, "\t", "    "))
				return
			}
			for _, r := range n.Data {
				if unicode.IsSpace(r) {
					space = b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") && !strings.HasSuffix(b.String(), " ")
					continue
				}
				if space {
					b.WriteByte(' ')
					space = false
				}
				b.WriteRune(r)
			}
			return
		}
		if n.Type != html.DocumentNode && n.Type != html.ElementNode {
			return
		}
		for _, a := range n.Attr {
			if a.Key == "hidden" || a.Key == "aria-hidden" && a.Val == "true" {
				return
			}
		}
		oldHeading, oldCode := heading, code
		block := false
		switch n.Data {
		case "head", "script", "style", "noscript", "template", "iframe", "object", "embed", "svg", "canvas", "audio", "video", "img", "form", "button", "textarea", "select":
			return
		case "h1", "h2", "h3", "h4", "h5", "h6":
			flush()
			heading = int(n.Data[1] - '0')
			block = true
		case "pre":
			flush()
			code = true
			block = true
		case "p", "div", "address", "section", "article", "main", "header", "footer", "aside", "blockquote", "figure", "figcaption", "nav", "hr", "dt", "dd", "ul", "ol", "table", "tr", "caption":
			flush()
			block = true
		case "li":
			flush()
			block = true
		case "td", "th":
			if b.Len() > 0 {
				b.WriteString(" | ")
				space = false
			}
		case "br":
			b.WriteByte('\n')
			space = false
		}

		index := 1
		if n.Data == "ol" {
			for _, a := range n.Attr {
				if a.Key == "start" {
					if v, err := strconv.Atoi(a.Val); err == nil {
						index = v
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			start := len(out)
			visit(child)
			if child.Type == html.ElementNode && child.Data == "li" && len(out) > start {
				mark := "• "
				if n.Data == "ol" {
					mark = strconv.Itoa(index) + ". "
					index++
				}
				out[start].body = mark + out[start].body
			}
		}
		if block {
			flush()
			heading, code = oldHeading, oldCode
		}
	}
	visit(root)
	flush()
	return out
}

// Wrap with a private shaper: canvas's shared shaper belongs to the UI thread.
// The native text tool can edit each paragraph (or its on-page fragment).
func paginateText(blocks []noteBlock) (*document.Document, error) {
	const margin = 38
	a4 := document.PaperSizes[0]
	d := new(document.Document)
	var p *document.Page
	var y int
	sh := canvas.NewShaper()
	tooLong := errors.New("too much text; split into smaller notes")
	for _, block := range blocks {
		family, size := "Sans", 12
		if block.heading > 0 {
			size = []int{0, 22, 18, 16, 15, 14, 13}[block.heading]
		}
		if block.code {
			family, size = "Mono", 11
		}
		lineHeight := size * 3 / 2
		params := text.Parameters{Font: canvas.GioFont(family, block.heading > 0, false), PxPerEm: fixed.I(size), MaxWidth: int(a4.W) - 2*margin}
		var lines []string
		for s := range strings.SplitSeq(block.body, "\n") {
			// Bound per-shape work on pathological unbroken lines.
			runes := []rune(s)
			if len(runes) == 0 {
				lines = append(lines, "")
			}
			for len(runes) > 0 {
				chunk := runes[:min(len(runes), 4096)]
				runes = runes[len(chunk):]
				sh.LayoutString(params, string(chunk))
				start, end := 0, 0
				for {
					g, ok := sh.NextGlyph()
					if !ok {
						break
					}
					end += int(g.Runes)
					if g.Flags&text.FlagLineBreak != 0 && end > start && end <= len(chunk) {
						line := string(chunk[start:end])
						if !block.code {
							line = strings.TrimSpace(line)
						}
						lines = append(lines, line)
						start = end
					}
				}
				if start != len(chunk) {
					return nil, errors.New("unable to wrap text safely")
				}
				if len(lines) > maxNotePages*50 {
					return nil, tooLong
				}
			}
		}
		for len(lines) > 0 {
			reserve := lineHeight
			if block.heading > 0 {
				reserve += 32
			}
			bottom := int(a4.H) - margin
			if p == nil || y+reserve > bottom {
				if len(d.Pages) >= maxNotePages {
					return nil, tooLong
				}
				p = document.NewPage(a4.W, a4.H, document.StylePlain, document.White)
				d.Pages = append(d.Pages, p)
				y = margin
			}
			count := min(len(lines), (bottom-y)/lineHeight)
			el := document.NewText(f32.Pt(margin, float32(y)), float32(size), document.Black, strings.Join(lines[:count], "\n"))
			el.SetAttr("font", canvas.FontAttr(family, block.heading > 0, false))
			if block.heading > 0 {
				el.SetAttr("inkHeading", strconv.Itoa(block.heading))
			}
			p.Layers[0].Items = append(p.Layers[0].Items, el)
			lines = lines[count:]
			y += count*lineHeight + 8
		}
	}
	return d, nil
}
