//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func TestTabletBottomTooltipAvoidsBothEdges(t *testing.T) {
	bounds := image.Rect(4, 4, 316, 208)
	size := image.Pt(134, 25)
	gap := 6
	for _, bar := range []image.Rectangle{image.Rect(4, 163, 53, 208), image.Rect(266, 163, 316, 208), image.Rect(270, 4, 316, 42)} {
		p := tabletControlTooltipPosition(bar, size, bounds, gap)
		r := image.Rectangle{Min: p, Max: p.Add(size)}
		if !r.In(bounds) || r.Overlaps(bar) {
			t.Errorf("tip %v overflows for control bar %v", r, bar)
		}
		if bar.Min.Y > 100 && r.Max.Y >= bar.Min.Y {
			t.Errorf("bottom tooltip opened outside the page: %v", r)
		}
	}
}

func TestTabletBottomZoomTipRoutedWithoutZooming(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
		pen   bool
	}{
		{"wide mouse", 900, false}, {"narrow S Pen", 292, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := testCrescentHarness(t)
			h.a.cfg.PenDock, h.a.cfg.KeepButtons = false, true
			h.size.X = tc.width
			h.frame()
			btn := tabletNamedControl(&h.r, "Zoom in")
			if btn.Empty() {
				t.Fatal("missing zoom-in target")
			}
			center := btn.Min.Add(btn.Size().Div(2))
			cursor := pointer.ID(13)
			if tc.pen {
				cursor |= 0x8000
			}
			old := h.a.cv.Zoom
			h.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: cursor, PenHover: tc.pen, Position: f32.Pt(float32(center.X), float32(center.Y))})
			h.frame()
			bar, label := h.a.tabletBottomTooltipTarget(image.Rectangle{})
			if label != "Zoom in" || bar != h.a.tourUI.zoom || h.a.cv.Zoom != old || h.a.doc.Dirty {
				t.Fatal("hover did not give an inert zoom label", bar, label)
			}
			h.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: cursor, PenHover: tc.pen, Position: f32.Pt(8, 80)})
			h.frame()
			if _, label = h.a.tabletBottomTooltipTarget(image.Rectangle{}); label != "" {
				t.Fatalf("label stuck after leaving: %q", label)
			}
		})
	}
}
