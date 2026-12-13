//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

func TestHomePenPreviewRouter(t *testing.T) {
	a := newSharedApp(t)
	a.home = true
	a.tourUI.on = false
	page := image.NewRGBA(image.Rect(0, 0, 168, 236))
	n := &noteInfo{name: "Syllabus", path: "syllabus.pdf", pages: 3, thumb: paint.NewImageOp(page), thumbSize: page.Bounds().Size()}
	other := &noteInfo{name: "Notes", path: "notes.dott"}
	p := &a.homeUI.penPreview
	var route input.Router
	now := time.Unix(10, 0)
	blocked := false
	scroll := false
	clicked := false
	frame := func() {
		var ops op.Ops
		g := layout.Context{Ops: &ops, Source: route.Source(), Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1000, 650))}
		clicked = n.click.Clicked(g) || clicked
		a.homePenPreviewStart(g)
		for i, n := range []*noteInfo{n, other} {
			at := offset(g, 120+i*190, 170)
			a.noteCard(g, n, 170)
			at.Pop()
		}
		if scroll {
			a.homeUI.list.Position.Offset++
		}
		a.homePenPreviewEnd(g, blocked)
		route.Frame(&ops)
	}
	hover := func(at f32.Point, id pointer.ID, pen bool) {
		route.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PenHover: pen, PointerID: id, Position: at})
		frame()
	}
	frame()
	frame()
	pos := f32.Pt(188, 249)
	hover(pos, 1, false)
	now = now.Add(time.Second)
	frame()
	if p.visible || p.note != nil {
		t.Fatal("mouse opened the stylus preview")
	}
	hover(pos, 0x8001, true)
	if p.note != n || p.visible {
		t.Fatalf("expected pending pen preview: %v %v", p.note, p.visible)
	}
	now = now.Add(200 * time.Millisecond)
	frame()
	if !p.visible || p.at != image.Pt(188, 249) {
		t.Fatalf("expected visible preview at pen: visible=%v position=%v", p.visible, p.at)
	}
	// A stylus contact at the card still reaches the regular clickable.
	route.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, PointerID: 2, PenContact: true, Buttons: pointer.ButtonPrimary, Position: pos})
	frame()
	if p.visible {
		t.Fatal("preview did not dismiss on contact")
	}
	route.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 2, PenContact: true, Position: pos})
	frame()
	if !clicked {
		t.Fatal("preview interfered with opening card")
	}
	hover(f32.Pt(380, 249), 0x8001, true)
	now = now.Add(200 * time.Millisecond)
	frame()
	if !p.visible || p.note != other {
		t.Fatal("preview did not switch to second card")
	}
	route.Queue(pointer.Event{Kind: pointer.Leave, Source: pointer.Mouse, PenHover: true, PointerID: 0x8001, Position: f32.Pt(-1, -1)})
	frame()
	if p.visible || p.note != nil {
		t.Fatal("hover exit left preview visible")
	}
	hover(pos, 0x8001, true)
	now = now.Add(200 * time.Millisecond)
	scroll = true
	frame()
	if p.visible || p.note != nil {
		t.Fatal("scroll left a stale preview")
	}
	scroll = false
	hover(pos, 0x8001, true)
	now = now.Add(200 * time.Millisecond)
	blocked = true
	frame()
	if p.visible || p.note != nil {
		t.Fatal("modal showed Library preview")
	}
}

func TestHomePenPreviewRectFits(t *testing.T) {
	for _, window := range []image.Point{image.Pt(800, 480), image.Pt(1280, 800), image.Pt(360, 800)} {
		bounds := image.Rectangle{Max: window}
		for _, pt := range []image.Point{{25, 25}, {window.X - 25, window.Y / 2}, {window.X / 2, window.Y - 22}} {
			r := homePenPreviewRect(window, pt, 10, 24, 350, 460)
			if r.Empty() || !r.In(bounds) || pt.In(r) {
				t.Fatalf("preview overlaps pointer or exceeds window: %v %v %v", window, pt, r)
			}
		}
	}
}

func TestSharpHoverClearsAndBoundsRaster(t *testing.T) {
	if p := sharpHoverSize(image.Pt(840, 1200)); p.X != 1152 || p.Y != 1152 {
		t.Fatalf("unbounded hover image: %v", p)
	}
	p := new(homePenPreview)
	p.note = &noteInfo{}
	cancelled := false
	p.sharpCancel = func() { cancelled = true }
	p.sharpLoading = true
	p.sharpSize = image.Pt(400, 600)
	start := p.sharpSeq
	p.clear()
	if !cancelled || p.note != nil || p.sharpSize != (image.Point{}) || p.sharpLoading || p.sharpSeq == start {
		t.Fatalf("stale raster was not cancelled and discarded: %#v", p)
	}
	r := homePenPreviewRect(image.Pt(1200, 800), image.Pt(600, 400), 10, 24, 570, 684)
	if r.Empty() || image.Pt(600, 400).In(r) || r.Dy() < 500 {
		t.Fatalf("large preview occludes the pen: %v", r)
	}
}
