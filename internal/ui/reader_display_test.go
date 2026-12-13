//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

func TestReaderDisplayControlsUseOnlyCurrentPage(t *testing.T) {
	doc := document.New()
	doc.Pages = append(doc.Pages, document.NewPage(500, 700, document.StylePlain, document.White))
	a := newKeyApp(t, doc).App
	a.allPages = true // existing Page Setup selection must not leak here
	var router input.Router
	size := image.Pt(980, 540)
	anchor := image.Rect(910, 26, 946, 62)
	frame, tap := penDockTestFramesWithRouter(&router, size, func(g C) {
		gg := g
		gg.Constraints = layout.Exact(anchor.Size())
		shift := op.Offset(anchor.Min).Push(g.Ops)
		a.readerDisplayButton(gg)
		shift.Pop()
		a.readerDisplayView(g, anchor)
	})
	tap(928, 44)
	if !a.readerDisplayOpen() || a.pageDisplay.panel.Empty() {
		t.Fatal("Display trigger did not open the panel")
	}
	bounds := func(text string) image.Rectangle {
		for _, node := range router.AppendSemantics(nil) {
			if node.Desc.Description == text || node.Desc.Label == text {
				return node.Desc.Bounds
			}
		}
		t.Fatalf("missing control %s", text)
		return image.Rectangle{}
	}
	click := func(text string) {
		r := bounds(text)
		tap(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	}
	wasLight := lightTheme
	click("Cream paper")
	if lightTheme != wasLight || doc.Pages[0].Background.Color != readerPaperColors[1].color || doc.Pages[1].Background.Color != document.White {
		t.Fatalf("wrong theme or paper after swatch: %+v / %+v", doc.Pages[0].Background, doc.Pages[1].Background)
	}
	click("Grid")
	if doc.Pages[0].Background.Style != document.StyleGraph || doc.Pages[1].Background.Style != document.StylePlain {
		t.Fatal("Grid was not confined to active page")
	}
	if !a.readerPageFormat(doc.Pages[0], func(b *document.Background) { b.GridStep = readerGridStep(0.8) }) || doc.Pages[0].Background.GridStep < 28 || doc.Pages[1].Background.GridStep != 0 {
		t.Fatal("custom spacing wasn't current-page only")
	}
	if !a.hist.Undo(doc) || doc.Pages[0].Background.GridStep != 0 {
		t.Fatal("spacing was not independently undoable")
	}
	if !a.hist.Undo(doc) || doc.Pages[0].Background.Style == document.StyleGraph || doc.Pages[0].Background.Color != readerPaperColors[1].color {
		t.Fatal("undo didn't restore previous format")
	}
	frame()
	a.closeReaderDisplay()
	var ops op.Ops
	g := C{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)}
	a.pageDisplay.menu.Click()
	a.showMenu = true
	a.readerDisplayMenuEntry(g)
	a.readerDisplayView(g, image.Rectangle{})
	if a.showMenu || !a.readerDisplayOpen() || a.pageDisplay.panel.Empty() {
		t.Fatal("More-menu fallback has no visible popover")
	}
	a.closeReaderDisplay()
	doc.Pages[0].Background = document.Background{Type: "pdf", PDFPath: "original.pdf", Color: document.White}
	frame()
	tap(928, 44)
	if !a.readerDisplayOpen() {
		t.Fatal("Display help didn't open on PDF")
	}
	for _, node := range router.AppendSemantics(nil) {
		if node.Desc.Description == "Cream paper" || node.Desc.Description == "Grid" {
			t.Fatalf("PDF paper control unexpectedly active: %+v", node.Desc)
		}
	}
	if a.readerPageFormat(doc.Pages[0], func(b *document.Background) { b.Color = readerPaperColors[3].color }) || doc.Pages[0].Background.PDFPath != "original.pdf" {
		t.Fatal("Paper format silently altered the PDF")
	}
}

func TestReaderDisplayPanelFitsBesidePages(t *testing.T) {
	g := C{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(950, 500))}
	a := image.Rect(880, 30, 920, 70)
	pageTray := image.Rect(730, 80, 945, 479)
	got := readerDisplayRect(g, a, pageTray)
	if !got.In(image.Rect(0, 0, 950, 500)) || got.Empty() || got.Overlaps(pageTray) || got.Min.Y < a.Max.Y {
		t.Fatalf("paper popup %v overlaps %v or the header", got, pageTray)
	}
}

func TestReaderDisplayImageValidation(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	f, err := storeReaderDisplayImage(dir, bytes.NewReader(b.Bytes()))
	if err != nil || filepath.Dir(f) != dir {
		t.Fatalf("valid image: %q %v", f, err)
	}
	if _, err = storeReaderDisplayImage(dir, bytes.NewReader(b.Bytes()[:8])); err == nil {
		t.Fatal("damaged image accepted")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("file cleanup: %d %v", len(entries), err)
	}
}
