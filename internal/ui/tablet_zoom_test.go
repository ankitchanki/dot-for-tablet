//go:build tabletpreview

package ui

import (
	"image"
	"math"
	"testing"

	"dot/internal/document"
)

// Tap the actual tablet zoom pill through the Gio event router.
func TestTabletZoomPill(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	a.cfg.TabletLayout.AlwaysZoom = true
	frame, tap := penDockTestFrames(image.Pt(1000, 800), func(gtx C) {
		drainBlocker(gtx)
		a.handleClicks(gtx)
		a.canvasArea(gtx)
	})
	z := a.cv.Zoom
	check := func(right int, want float32) {
		t.Helper()
		r := a.tourUI.zoom
		tap(r.Max.X-right, (r.Min.Y+r.Max.Y)/2)
		for range 14 {
			frame()
		}
		if math.Abs(float64(a.cv.Zoom-want)) > .001 || a.doc.Dirty {
			t.Fatalf("pill -%d: zoom %.4f, want %.4f; dirty %t", right, a.cv.Zoom, want, a.doc.Dirty)
		}
	}
	check(60, z*1.2)                                               // +
	check(136, z)                                                  // −
	check(24, (1000*float32(uiScale)/100-64)/a.doc.Pages[0].Width) // fit width
}
