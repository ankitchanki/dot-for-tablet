//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"dot/internal/document"
	"dot/internal/export"
)

func TestPenDockTooltipBounds(t *testing.T) {
	bounds := image.Rect(4, 4, 216, 302)
	dims := image.Pt(88, 21)
	for _, tc := range []struct {
		name   string
		button image.Rectangle
		axis   layout.Axis
		right  bool
		want   image.Point
	}{
		{"left", image.Rect(5, 75, 49, 119), layout.Vertical, false, image.Pt(57, 87)},
		{"right", image.Rect(171, 75, 215, 119), layout.Vertical, true, image.Pt(75, 87)},
		{"top", image.Rect(45, 50, 89, 94), layout.Horizontal, false, image.Pt(23, 102)},
		{"short-bottom", image.Rect(5, 257, 49, 301), layout.Horizontal, false, image.Pt(4, 228)},
		{"right-corner", image.Rect(171, 275, 215, 319), layout.Vertical, true, image.Pt(75, 281)},
	} {
		if got := penDockTooltipPosition(tc.button, dims, bounds, 8, tc.axis, tc.right); got != tc.want {
			t.Errorf("%s position=%v want %v", tc.name, got, tc.want)
		} else if !(image.Rectangle{Min: got, Max: got.Add(dims)}).In(bounds) {
			t.Errorf("%s exceeds pane", tc.name)
		}
	}
}

func TestPenDockTooltipHoverDoesNotAct(t *testing.T) {
	for _, tc := range []struct {
		edge  string
		width int
		pen   bool
	}{
		{"left", 900, true},
		{"right", 900, false},
		{"top", 900, true},
		{"right-narrow", 260, true},
	} {
		t.Run(tc.edge, func(t *testing.T) {
			h := testCrescentHarness(t)
			edge := tc.edge
			if tc.width < 300 {
				edge = "right"
			}
			h.a.cfg.PenDockEdge = edge
			h.size.X = tc.width
			h.frame()
			r := h.a.penDock.railRect
			if r.Empty() {
				t.Fatal("no rail")
			}
			button := tabletNamedControl(&h.r, "Pen")
			if button.Empty() {
				t.Fatal("Pen has no actionable accessibility label")
			}
			at := button.Min.Add(button.Size().Div(2))
			it := pointer.ID(41)
			if tc.pen {
				it |= 0x8000
			}
			move := func(p image.Point) {
				h.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: it, PenHover: tc.pen, Position: f32.Pt(float32(p.X), float32(p.Y))})
				h.frame()
			}
			active := h.a.cv.Tool
			move(at)
			p := &h.a.penDock
			if !p.buttons[dockPen].Hovered() || p.buttons[dockPen].Pressed() || h.a.cv.Tool != active || p.wheel.open || p.drag.down || h.a.doc.Dirty {
				t.Fatal("hover must highlight, not click or write")
			}
			h.proof(t, "pendock-compact-tooltip-"+tc.edge)
			move(image.Pt(h.size.X/2, h.size.Y/2))
			if edge == "top" {
				move(image.Pt(h.size.X/2, h.size.Y/2+100))
			}
			if p.buttons[dockPen].Hovered() {
				t.Fatal("tooltip stayed on hover exit")
			}
			h.tap(at)
			if !p.wheel.open {
				t.Fatal("regular tap must still open tool")
			}
		})
	}
}

func TestPenDockTooltipStickyNoteHover(t *testing.T) {
	h := testCrescentHarness(t)
	orig := document.New()
	var b bytes.Buffer
	if err := export.PDF(&b, orig); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "sticky.pdf")
	if err := os.WriteFile(p, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	page := orig.Pages[0]
	h.a.setDocument(document.NewPDFDocument(p, [][2]float32{{page.Width, page.Height}}), "")
	h.frame()
	button := tabletNamedControl(&h.r, "Add sticky note")
	if button.Empty() {
		t.Fatal("Sticky note has no actionable accessibility label")
	}
	at := button.Min.Add(button.Size().Div(2))
	h.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: 0x8041, PenHover: true, Position: f32.Pt(float32(at.X), float32(at.Y))})
	h.frame()
	if !h.a.penDock.buttons[dockSticky].Hovered() || h.a.pdfSticky.show || h.a.doc.Dirty {
		t.Fatal("expected hover without adding or changing a sticky note")
	}
	h.proof(t, "pendock-sticky-tooltip-left")
}
