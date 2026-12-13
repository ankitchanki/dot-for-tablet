//go:build tabletpreview

package ui

import (
	"gioui.org/io/input"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/pdf"
	"gioui.org/f32"
)

func TestTabletPDFHighlightsIndexFavoritesAndReorder(t *testing.T) {
	path := os.Getenv("PDF_HIGHLIGHT_FIXTURE")
	if path == "" {
		t.Skip("set PDF_HIGHLIGHT_FIXTURE to synthetic text-30.pdf")
	}
	sizes, err := pdf.PageSizes(path)
	if err != nil {
		t.Fatal(err)
	}
	line, err := pdf.PageText(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	end := strings.IndexAny(string(line), "\r\n")
	if end < 4 {
		t.Fatal("fixture text missing")
	}
	rects, _, err := pdf.TextRects(path, 0, [][2]int{{0, end}})
	if err != nil || len(rects[0]) != 1 {
		t.Fatalf("fixture line: %v %v", rects, err)
	}
	box := rects[0][0]
	d := document.NewPDFDocument(path, sizes[:2])
	stroke := &document.Stroke{Tool: document.ToolHighlighter, Color: color.NRGBA{R: 255, G: 170, A: 130}, Width: box[3] - box[1], Points: []f32.Point{f32.Pt(box[0], (box[3]+box[1])/2), f32.Pt(box[2], (box[3]+box[1])/2)}}
	page := d.Pages[0]
	page.TopLayer().Items = append(page.TopLayer().Items, stroke)
	scribble := &document.Stroke{Tool: document.ToolHighlighter, Color: stroke.Color, Width: 6, Points: []f32.Point{f32.Pt(10, 40), f32.Pt(30, 90), f32.Pt(44, 45)}}
	d.Pages[1].TopLayer().Items = append(d.Pages[1].TopLayer().Items, scribble)
	foreign := document.NewPDFDocument("different.pdf", sizes[:1]).Pages[0]
	foreign.TopLayer().Items = append(foreign.TopLayer().Items, stroke)
	d.Pages = append(d.Pages, foreign)
	a := newSharedApp(t)
	defer func() { a.cv.DropCaches(); pdf.Trim(nil, 0) }()
	a.doc = d
	a.cv.SetDocument(d)
	a.pdfHighlights = pdfHighlightIndex{source: path, doc: d, active: true}
	a.requestPDFHighlights(path)
	select {
	case f := <-a.results:
		f()
	case <-time.After(15 * time.Second):
		t.Fatal("PDF highlight index timed out")
	}
	s := &a.pdfHighlights
	if len(s.rows) != 2 || !strings.Contains(s.rows[0].excerpt, "Synthetic tablet PDF performance worksheet") || s.rows[1].excerpt != "" {
		t.Fatalf("did not distinguish a real line from a page mark: %v / %q %q", len(s.rows), s.rows[0].excerpt, s.rows[1].excerpt)
	}
	r := &s.rows[0]
	d.Pages[0], d.Pages[1] = d.Pages[1], d.Pages[0]
	if liveHighlightRow(d, path, r) != 1 || !a.jumpPDFHighlight(r) {
		t.Fatal("reordered source could not be followed")
	}
	if !a.starPDFHighlight(r) || !r.stroke.Favorite || stroke.Favorite {
		t.Fatal("star did not replace immutable stroke")
	}
	s.favorites = true
	s.filterRows()
	if len(s.visible) != 1 || s.visible[0] != 0 {
		t.Fatal("star filter mismatch")
	}
	d.Pages = d.Pages[:2] // the other-source sentinel is not a fixture file
	p := filepath.Join(t.TempDir(), "starred.dott")
	if err := reserveNotebookSave(p)(d); err != nil {
		t.Fatal(err)
	}
	out, err := document.OpenFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Pages[1].Layers[0].Items[0].(*document.Stroke).Favorite {
		t.Fatal("favorite was lost after reopen")
	}
	if !a.hist.Undo(d) || page.Layers[0].Items[0].(*document.Stroke).Favorite {
		t.Fatal("star could not be undone")
	}
}

func TestTabletPDFHighlightsPagesControls(t *testing.T) {
	path := os.Getenv("PDF_HIGHLIGHT_FIXTURE")
	if path == "" {
		t.Skip("needs synthetic text-30 fixture")
	}
	d := document.NewPDFDocument(path, [][2]float32{{595, 842}, {595, 842}})
	target := d.Pages[1]
	target.TopLayer().Items = append(target.TopLayer().Items, &document.Stroke{
		Tool: document.ToolHighlighter, Color: color.NRGBA{R: 255, G: 170, A: 130},
		Width: 7, Points: []f32.Point{f32.Pt(105, 340), f32.Pt(120, 365), f32.Pt(135, 340)},
	})
	a := newSharedApp(t)
	defer func() { a.cv.DropCaches(); pdf.Trim(nil, 0) }()
	a.home, a.showPages, a.cfg.PenDock = false, true, true
	a.doc = d
	a.cv.SetDocument(d)
	r := new(input.Router)
	frame, tap := penDockTestFramesWithRouter(r, image.Pt(1024, 700), func(g C) {
		a.drainResults()
		drainBlocker(g)
		a.handleClicks(g)
		a.canvasArea(g)
	})
	tapNamed := func(label string) {
		t.Helper()
		box := tabletNamedControl(r, label)
		if box.Empty() {
			t.Fatalf("Missing control %q", label)
		}
		hit := box.Min.Add(box.Size().Div(2))
		tap(hit.X, hit.Y)
	}
	tapNamed("Highlighted text")
	if !a.pdfHighlights.active || len(a.pdfHighlights.rows) != 1 {
		t.Fatal("Pages did not show highlight index")
	}
	tapNamed("Star highlight")
	if !target.TopLayer().Items[0].(*document.Stroke).Favorite {
		t.Fatal("star did not persist to the page")
	}
	tapNamed("Page mark")
	for range 60 {
		frame()
	}
	if a.showPages || a.cv.Current() != 1 {
		t.Fatalf("marked location not reached: showPages=%v page=%d", a.showPages, a.cv.Current())
	}
}
