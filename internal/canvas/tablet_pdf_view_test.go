//go:build tabletpreview

package canvas

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/unit"

	"dot/internal/document"
	"dot/internal/marks"
)

func TestTabletPDFViewFitAndRotate(t *testing.T) {
	tt := newTouchTest(t)
	c := tt.c
	draw := func(w, h int, dp float32) {
		g := tt.gtx
		g.Constraints = layout.Exact(image.Pt(w, h))
		g.Metric = unit.Metric{PxPerDp: dp, PxPerSp: dp}
		g.Now = c.now.Add(16 * time.Millisecond)
		g.Ops.Reset()
		c.PDFPadding(0, int(80*dp), int(80*dp))
		c.Layout(g)
	}
	for _, first := range [][2]float32{{595, 842}, {842, 595}, {800, 9000}} {
		// A much wider next page must not shrink the opening sheet.
		c.SetDocument(document.NewPDFDocument("", [][2]float32{first, {1800, 842}}))
		for _, size := range []image.Point{{1080, 2400}, {2400, 1080}, {850, 1300}} {
			draw(size.X, size.Y, 2)
			p := c.Doc.Pages[0]
			tl := c.toScreen(p, f32.Point{})
			br := c.toScreen(p, f32.Pt(p.Width, p.Height))
			want := min((float32(size.X)-128)/(p.Width*2), (float32(size.Y)-320)/(p.Height*2))
			if c.zooming || tl.X < 63.99 || tl.Y < 159.99 || br.X > float32(size.X)-63.99 || br.Y > float32(size.Y)-159.99 || math.Abs(float64(c.Zoom-want)) > .00001 {
				t.Fatalf("%v in %v: bounds %v..%v at %.6f; want %.6f", first, size, tl, br, c.Zoom, want)
			}
			t.Logf("%.0fx%.0f in %v: %.2f%%, %v..%v", first[0], first[1], size, c.Zoom*100, tl, br)
		}
		// A pinch on oversized pages should not jump to the usual 10% floor.
		before := c.Zoom
		c.zoomAt(c.center(), 1.1)
		if math.Abs(float64(c.Zoom/before-1.1)) > .001 {
			t.Fatal("first pinch jumped")
		}
	}
	d := document.NewPDFDocument("", [][2]float32{{595, 842}, {595, 842}, {595, 842}})
	c.SetDocument(d)
	v := marks.PDFView{Zoom: 2.3, X: 20, Y: 1000}
	c.RestorePDFView(v)
	for _, dp := range []float32{2, 1.5} {
		for _, size := range []image.Point{{1080, 1920}, {1920, 1080}, {470, 700}, {720, 480}, {1440, 900}, {720, 1080}} {
			draw(size.X, size.Y, dp)
			got, ready, _ := c.PDFView()
			if !ready || got.Zoom != v.Zoom || math.Abs(float64(got.X-v.X)) > .001 || math.Abs(float64(got.Y-v.Y)) > .001 || c.Current() != 1 {
				t.Fatalf("manual view not preserved at %v: %+v; page %d", size, got, c.Current())
			}
		}
	}
	c.SetDocument(document.New())
	draw(1080, 1920, 2)
	if _, ok, _ := c.PDFView(); ok || c.Zoom != 1.25 {
		t.Fatal("PDF zoom leaked into a new notebook")
	}
}
