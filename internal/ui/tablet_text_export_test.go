//go:build tabletpreview

package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestTabletTextExports(t *testing.T) {
	a := exportTestApp(2)
	makeText := func(x, y float32, s string) *document.RawElement {
		return document.NewText(f32.Pt(x, y), 12, document.Black, s)
	}
	top := makeText(6, 3, "नमस्ते & Hello")
	top.SetAttr("inkHeading", "2")
	p := a.doc.Pages[0]
	p.Background.PDFPath = "/private/not-in-export.pdf"
	p.Layers[0].Items = []document.Item{makeText(50, 40, "second"), makeText(4, 40, "first\nnext"), top, &document.Stroke{}, &document.RawElement{Name: "image", Inner: "PRIVATE_IMAGE"}}
	p.Layers = append(p.Layers, &document.Layer{Hidden: true, Items: []document.Item{makeText(1, 1, "SECRET")}})
	a.doc.Pages[1].Layers[0].Items = []document.Item{makeText(12, 6, "<script>alert(1)</script> ![img](https://example.invalid)")}
	web := string(typedNotes(a.doc, "</title><script>", ".html"))
	md := string(typedNotes(a.doc, "title", ".md"))
	for _, out := range []string{web, md} {
		for _, bad := range []string{"SECRET", "PRIVATE_IMAGE", "/private/", "<script>"} {
			if strings.Contains(out, bad) {
				t.Fatalf("unsafe/private output: %s", bad)
			}
		}
		if !strings.Contains(out, "नमस्ते") || !strings.Contains(out, "first") || !strings.Contains(out, "second") || strings.Index(out, "first") > strings.Index(out, "second") || strings.Index(out, "second") > strings.Index(out, "alert(1)") {
			t.Fatalf("lost reading order: %s", out)
		}
	}
	if !strings.Contains(web, "<h2>नमस्ते &amp; Hello</h2>") || !strings.Contains(web, "first<br>next") || strings.Count(web, "<section ") != 2 || !strings.Contains(web, "default-src 'none'") {
		t.Fatalf("HTML: %s", web)
	}
	if !strings.HasPrefix(md, "## नमस्ते") || !strings.Contains(md, "first  \nnext") || strings.Contains(md, "![img]") || !strings.Contains(md, "\n---\n") {
		t.Fatalf("Markdown: %s", md)
	}
	if p.Layers[0].Items[2] != top {
		t.Fatal("export mutated the notebook")
	}
}

func TestTabletTextExportMenuSkipsInkOnly(t *testing.T) {
	for _, html := range []bool{false, true} {
		k := newKeyApp(t, document.New())
		k.doc.Pages[0].Layers[0].Items = []document.Item{&document.Stroke{}}
		k.results = make(chan func(), 1)
		k.showMenu = true
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1270, 800)), Source: k.r.Source(), Now: time.Now()}
		k.menu(gtx)
		if html {
			k.exportHTML.Click()
		} else {
			k.exportMD.Click()
		}
		k.handleClicks(gtx)
		if k.showMenu {
			t.Fatal("menu remained open")
		}
		select {
		case apply := <-k.results:
			apply()
		case <-time.After(2 * time.Second):
			t.Fatal("export not invoked")
		}
		if !strings.HasPrefix(k.toast, "No visible typed text") {
			t.Fatalf("missing ink-only warning: %q", k.toast)
		}
	}
}
