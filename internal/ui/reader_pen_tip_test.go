//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

func TestTabletReaderHeaderRequiresPenHover(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	var route input.Router
	frame := func() {
		var ops op.Ops
		g := C{Ops: &ops, Source: route.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(1000, 680))}
		a.penDockMiniBar(g)
		route.Frame(&ops)
	}
	frame()
	frame()
	for i, tip := range a.penDock.readerTips {
		if tip.bounds.Empty() || tip.hover {
			t.Fatalf("tile %q: %v", tip.label, tip)
		}
		if i > 0 && tip.bounds.Min.X-a.penDock.readerTips[i-1].bounds.Max.X != 10 {
			t.Fatalf("nonuniform gap before %s", tip.label)
		}
	}
	at := a.readerChrome.pages.Min.Add(image.Pt(24, 24))
	loc := f32.Pt(float32(at.X), float32(at.Y))
	id := pointer.ID(0x8001)
	hover := func(p f32.Point, pen bool) {
		route.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PenHover: pen, PointerID: id, Position: p})
		frame()
	}
	hover(loc, false)
	if a.penDock.readerTips[3].hover {
		t.Fatal("mouse revealed label")
	}
	hover(loc, true)
	if !a.penDock.readerTips[3].hover {
		t.Fatal("pen did not reveal Pages label")
	}
	hover(f32.Pt(-1, -1), true)
	if a.penDock.readerTips[3].hover {
		t.Fatal("label stayed after pen left")
	}
}
