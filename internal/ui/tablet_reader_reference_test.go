//go:build tabletpreview

package ui

import (
	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTabletReaderReferenceActionsTogether(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	d := document.New()
	d.Pages[0].Background.Style = document.StyleGraph
	d.Pages[0].Background.Color = readerPaperColors[1].color
	d.Pages[0].TopLayer().Items = append(d.Pages[0].TopLayer().Items, document.NewText(f32.Pt(48, 44), 21, document.Black, "Project Architecture Notes"))
	for i := 0; i < 2; i++ {
		d.Pages = append(d.Pages, d.Pages[0].Clone())
	}
	a := newKeyApp(t, d).App
	a.applySettings()
	a.cfg.PenDock = true
	a.path = filepath.Join(t.TempDir(), "Project Notebook.dott")
	a.cfg.PenDockEdge = "left"
	prior := lightTheme
	applyTheme(true, a.th)
	defer applyTheme(prior, a.th)
	r := new(input.Router)
	sz := image.Pt(1344, 756)
	var ops *op.Ops
	frame, tap := penDockTestFramesWithRouter(r, sz, func(g C) {
		ops = g.Ops
		drainBlocker(g)
		a.handleClicks(g)
		a.canvasArea(g)
	})
	tapText := func(name string) {
		t.Helper()
		hit := tabletNamedControl(r, name)
		if hit.Empty() {
			t.Fatalf("%q missing", name)
		}
		p := hit.Min.Add(hit.Size().Div(2))
		tap(p.X, p.Y)
		frame()
	}
	frame()
	share, search, display, pages, layers, more := a.exportUI.sharePopover.anchor, tabletNamedControl(r, "Search"),
		a.readerChrome.display, a.pagesPopup.anchor, a.readerChrome.layer, tabletNamedControl(r, "More reader actions")
	prev := image.Rectangle{}
	for _, hit := range []image.Rectangle{share, search, display, pages, layers, more} {
		if hit.Empty() || hit.Min.X < prev.Max.X+8 || hit.Max.X > sz.X-8 || absToolbarTest(hit.Min.Y+hit.Dy()/2-share.Min.Y-share.Dy()/2) > 1 {
			t.Fatalf("reader controls should share a centerline and leave independent gaps: previous %v, current %v", prev, hit)
		}
		prev = hit
	}
	x := (display.Max.X + pages.Min.X) / 2
	tap(x, pages.Min.Y+pages.Dy()/2)
	frame()
	if a.showPages || a.readerDisplayOpen() || a.showMenu {
		t.Fatal("a gap between controls opened a toolbar panel")
	}
	out := os.Getenv("DOT_READER_SNAP")
	if out != "" {
		w, err := headless.NewWindow(sz.X, sz.Y)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Release()
		w.Frame(ops)
		im := image.NewRGBA(image.Rectangle{Max: sz})
		if err := w.Screenshot(im); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(out, "Dot_Tablet_Separated_Toolbar.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, im); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if a.pagesPopup.anchor.Empty() || a.readerChrome.layer.Empty() || a.readerChrome.display.Empty() {
		t.Fatal("right header was not routed from actual bounds")
	}
	if a.readerChrome.display.Min.X >= a.pagesPopup.anchor.Min.X || a.pagesPopup.anchor.Max.X > a.readerChrome.layer.Min.X {
		t.Fatalf("wrong control order: %v %v %v", a.readerChrome.display, a.pagesPopup.anchor, a.readerChrome.layer)
	}
	c := a.pagesPopup.anchor.Min.Add(a.pagesPopup.anchor.Size().Div(2))
	tap(c.X, c.Y)
	frame()
	tapText("Page Style & Display")
	if !a.showPages || !a.readerDisplayOpen() || a.pagesPopup.panel.Empty() || a.pageDisplay.panel.Empty() || a.pagesPopup.panel.Overlaps(a.pageDisplay.panel) {
		t.Fatalf("separate trays did not fit: Pages %v Display %v", a.pagesPopup.panel, a.pageDisplay.panel)
	}
	if out != "" {
		w, err := headless.NewWindow(sz.X, sz.Y)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Release()
		w.Frame(ops)
		im := image.NewRGBA(image.Rectangle{Max: sz})
		if err := w.Screenshot(im); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(out, "Dot_Tablet_Reader_Pages_Display.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, im); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	tapText("Layers")
	if !a.readerLayersOpen() || a.readerDisplayOpen() || a.showPages || !a.cv.EraseActiveLayerOnly {
		t.Fatal("layer overlay and erase scope incorrect")
	}
	tapText("All visible")
	if a.cv.EraseActiveLayerOnly {
		t.Fatal("explicit scope did not update")
	}
	tapText("Active layer")
	if !a.cv.EraseActiveLayerOnly {
		t.Fatal("active layer protection did not restore")
	}
}
func TestPenDockOnlyFadesDuringStylusWriting(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	var o op.Ops
	g := layout.Context{Ops: &o, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now()}
	if a.penDockWritingOpacity(g, false) != 1 {
		t.Fatal("dock should start at full opacity")
	}
	if a.penDockWritingOpacity(g, true) > .4 {
		t.Fatal("dock did not fade for active writing")
	}
	g.Now = g.Now.Add(time.Second)
	a.penDockWritingOpacity(g, false)
	g.Now = g.Now.Add(time.Second)
	if a.penDockWritingOpacity(g, false) != 1 {
		t.Fatal("dock never restored opacity")
	}
}
