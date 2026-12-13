//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/settings"
)

func TestPenDockMagneticSlots(t *testing.T) {
	h := testCrescentHarness(t)
	a := h.a
	a.cfg.PenDockFollow = true
	p := &a.penDock
	center := func(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }
	original := center(p.gripRect)
	drop := image.Pt(h.size.X/2+75, 88)
	h.send(pointer.Press, pointer.Touch, original)
	h.send(pointer.Move, pointer.Touch, drop)
	h.frame()
	if !p.drag.down || !p.drag.moved || a.cfg.PenDockEdge != "" || !a.cfg.PenDockFollow {
		t.Fatalf("drag must show guides without committing before release: %#v", p.drag)
	}
	h.proof(t, "pendock-snap-guides")
	h.send(pointer.Release, pointer.Touch, drop)
	h.frame()
	if p.drag.down || a.cfg.PenDockFollow || a.cfg.PenDockEdge != "top" || settings.Load().PenDockEdge != "top" {
		t.Fatalf("top slot or persistence failed: %+v", p.drag)
	}
	if r := p.railRect; r.Dx() < r.Dy() || center(r).X != h.size.X/2 || r.Min.Y != 76 || p.gripRect.Empty() {
		t.Fatalf("top rail must be horizontal, centered, and draggable: rail=%v grip=%v", r, p.gripRect)
	}
	h.proof(t, "pendock-snap-top")
	// The preference survives settings reload, still exposes top tools, and
	// can be moved back by its grip instead of painting on the page.
	r := p.railRect
	h.tap(image.Pt(r.Min.X+22, center(r).Y))
	if !p.wheel.open {
		t.Fatal("top slot did not expose the pen controls")
	}
	p.wheel.open = false
	h.swipe(center(p.gripRect), image.Pt(h.size.X-15, h.size.Y/2+15), pointer.Touch)
	if r := p.railRect; r.Max.X != h.size.X || center(r).Y != h.size.Y/2 || settings.Load().PenDockEdge != "right" || a.doc.Dirty {
		t.Fatalf("right slot failed: %v", r)
	}
	h.swipe(center(p.gripRect), image.Pt(12, h.size.Y/2-10), pointer.Touch)
	if r := p.railRect; r.Min.X != 0 || center(r).Y != h.size.Y/2 || settings.Load().PenDockEdge != "left" || a.doc.Dirty {
		t.Fatalf("left slot failed: %v", r)
	}
}

func TestPenDockSnapTargetsAvoidAccidentalTopOnSmallPanes(t *testing.T) {
	area := image.Rect(0, 76, 900, 724)
	for _, tc := range []struct {
		p    f32.Point
		top  bool
		want string
	}{
		{f32.Pt(465, 99), true, "top"},
		{f32.Pt(465, 99), false, ""},
		{f32.Pt(50, 100), true, ""},
		{f32.Pt(17, 434), true, "left"},
		{f32.Pt(855, 404), true, "right"},
		{f32.Pt(450, 400), true, ""},
	} {
		if got := penDockSnapTarget(area, tc.p, 52, tc.top); got != tc.want {
			t.Errorf("%v top=%v: %q, want %q", tc.p, tc.top, got, tc.want)
		}
	}

	h := testCrescentHarness(t)
	h.a.cfg.PenDockEdge = "top"
	h.size.X = 250
	h.frame()
	if r := h.a.penDock.railRect; r.Empty() || r.Dx() >= r.Dy() || h.a.cfg.PenDockEdge != "top" {
		t.Fatalf("narrow pane clipped tools or rewrote top preference: %v", r)
	}
	h.size.X = 900
	h.frame()
	if r := h.a.penDock.railRect; r.Empty() || r.Dx() <= r.Dy() {
		t.Fatalf("expanded pane did not restore horizontal top dock: %v", r)
	}
}
