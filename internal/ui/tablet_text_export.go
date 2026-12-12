package ui

import (
	"bytes"
	"cmp"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"

	"dot/internal/document"
)

// Export visible typed notes, not a rendering of the paper. The menu is
// explicit about this distinction: ink and backgrounds still need PDF.
func (a *App) exportTypedNotes(ext string) {
	a.showMenu = false
	a.cv.FinishText()
	title, snapshot := a.baseName(), a.doc.Snapshot()
	a.async(func() func() {
		b := typedNotes(snapshot, title, ext)
		return func() {
			if len(b) == 0 {
				a.notify("No visible typed text. Use PDF for handwriting and pictures.")
				return
			}
			a.exportBytes(title+ext, b, "Exported typed text only · use PDF for the original layout")
		}
	})
}

type exportNoteBlock struct {
	x, y    float32
	heading int
	text    string
}

// typedNotes produces a standalone, script-free HTML document or a
// Markdown document in page/reading order. Never emit raw element XML,
// hidden layers, file paths, links or embedded image data.
func typedNotes(d *document.Document, title, ext string) []byte {
	var b bytes.Buffer
	web := ext == ".html"
	if web {
		b.WriteString(`<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none';style-src 'unsafe-inline';base-uri 'none';form-action 'none'">
<title>`)
		b.WriteString(html.EscapeString(title))
		b.WriteString(`</title>
<style>body{font:1.1rem/1.65 system-ui,sans-serif;color:#222733;background:#faf9f5;margin:auto;padding:1.5rem;max-width:44rem;overflow-wrap:anywhere}section+section{border-top:1px solid #aaa;margin-top:2em;padding-top:1em;break-before:page}p,h1,h2,h3,h4,h5,h6{white-space:pre-wrap}h1,h2,h3,h4,h5,h6{line-height:1.25} @media print{body{background:white;padding:0}section+section{border:none}}</style>
</head><body>
`)
	}
	anyText := false
	for i, p := range d.Pages {
		var blocks []exportNoteBlock
		for _, layer := range p.Layers {
			if layer.Hidden {
				continue
			}
			for _, item := range layer.Items {
				e, ok := item.(*document.RawElement)
				if !ok || e.Name != "text" {
					continue
				}
				text := strings.ReplaceAll(strings.ReplaceAll(e.Text(), "\r\n", "\n"), "\r", "\n")
				if strings.TrimSpace(text) == "" {
					continue
				}
				level, _ := strconv.Atoi(e.Attr("inkHeading"))
				if level < 1 || level > 6 {
					level = 0
				}
				blocks = append(blocks, exportNoteBlock{x: e.Float("x"), y: e.Float("y"), text: text, heading: level})
			}
		}
		slices.SortStableFunc(blocks, func(a, b exportNoteBlock) int { return cmp.Or(cmp.Compare(a.y, b.y), cmp.Compare(a.x, b.x)) })
		if web {
			fmt.Fprintf(&b, "<section aria-label=\"Page %d\">\n", i+1)
		} else if i > 0 {
			b.WriteString("\n---\n\n")
		}
		for _, block := range blocks {
			anyText = true
			if web {
				tag := "p"
				if block.heading != 0 {
					tag = "h" + strconv.Itoa(block.heading)
				}
				body := strings.ReplaceAll(html.EscapeString(block.text), "\n", "<br>")
				fmt.Fprintf(&b, "<%s>%s</%s>\n", tag, body, tag)
			} else {
				if block.heading != 0 {
					b.WriteString(strings.Repeat("#", block.heading) + " ")
				}
				writeLiteralMarkdown(&b, block.text)
				b.WriteString("\n\n")
			}
		}
		if web {
			b.WriteString("</section>\n")
		}
	}
	if !anyText {
		return nil
	}
	if web {
		b.WriteString("</body></html>\n")
	}
	return b.Bytes()
}

// Preserve hard line breaks. Escape markup in typed text so a note such
// as an HTML example or a Markdown image remains text, not an active tag.
func writeLiteralMarkdown(b *bytes.Buffer, s string) {
	for _, r := range s {
		switch r {
		case '\n':
			b.WriteString("  \n")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '&':
			b.WriteString("&amp;")
		case '\\', '*', '_', '[', ']', '`', '#', '~', '|':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
}
