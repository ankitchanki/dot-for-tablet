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
)

func TestTabletPressurePillRetainsDiagnosticsAndTouchTargets(t *testing.T) {
	a := newSharedApp(t)
	for _, tt := range []struct {
		width int
		pen   bool
		label string
	}{
		{320, false, "Simulated pressure"},
		{198, true, "Stylus pressure"},
		{150, false, "Simulated pressure"},
	} {
		a.in.PressureSeen = tt.pen
		var router input.Router
		var ops op.Ops
		frame := func() D {
			ops.Reset()
			g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(tt.width, 100)}}
			d := a.zoomPill(g)
			router.Frame(&ops)
			return d
		}
		d := frame()
		if d.Size.X > tt.width || (tt.width >= 196 && d.Size.Y != tabletZoomTouchSize) {
			t.Fatalf("pill dimensions at width %d: %v", tt.width, d.Size)
		}
		var find func([]input.SemanticNode, string) image.Rectangle
		find = func(nodes []input.SemanticNode, label string) image.Rectangle {
			for _, n := range nodes {
				if n.Desc.Description == label {
					return n.Desc.Bounds
				}
				if r := find(n.Children, label); !r.Empty() {
					return r
				}
			}
			return image.Rectangle{}
		}
		nodes := router.AppendSemantics(nil)
		if b := find(nodes, tt.label); b.Empty() {
			t.Fatalf("width %d missing pressure diagnostic %q: %#v", tt.width, tt.label, nodes)
		}
		for _, text := range []string{"Zoom out", "Zoom in", "Fit width"} {
			b := find(nodes, text)
			if b.Dx() < 44 || b.Dy() < 44 || b.Max.X > tt.width {
				t.Fatalf("width %d: %q must have accessible touch bounds, got %v", tt.width, text, b)
			}
		}
		b := find(nodes, "Zoom in")
		at := f32.Pt(float32(b.Min.X+2), float32(b.Min.Y+2))
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, Position: at})
		router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, Position: at})
		if !a.zoomIn.Clicked(C{Source: router.Source()}) {
			t.Fatalf("width %d: tap outside decorative surface did not reach zoom action", tt.width)
		}
	}
}

// The two reader corners should look like one family of controls without
// squeezing the validated narrow-mode touch targets.
func TestTabletReaderMatchesBottomPillDimensions(t *testing.T) {
	a := newSharedApp(t)
	a.home, a.cfg.PenDock, a.cfg.KeepButtons = false, true, true
	var ops op.Ops
	g := C{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(800, 600)}}
	left, right := a.cornersPill(g), a.zoomPill(g)
	want := image.Pt(tabletBottomPillWidth, tabletZoomTouchSize)
	if left.Size != want || right.Size != want {
		t.Fatalf("page and zoom controls should share %v, left %v right %v", want, left.Size, right.Size)
	}
	g.Constraints.Max.X = 320
	if a.pairedTabletBottomPills(g) {
		t.Fatal("narrow layouts must not reserve two wide pill backgrounds")
	}
}
