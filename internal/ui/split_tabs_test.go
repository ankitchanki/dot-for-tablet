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
	"gioui.org/unit"
)

func paneTabBounds(r *input.Router, label string) (image.Rectangle, bool) {
	for _, n := range r.AppendSemantics(nil) {
		if n.Desc.Description == label {
			return n.Desc.Bounds, n.Desc.Selected
		}
	}
	return image.Rectangle{}, false
}

func TestTabletSplitPaneTabsWideAndNarrow(t *testing.T) {
	a, p := newPaletteApp(t), newPaletteApp(t)
	a.path, p.path = "/local/Left concepts.dott", "/local/Right examples.dott"
	a.pane, a.paneActive, a.splitFrac = p.App, true, .5
	a.isPane, p.isPane = false, true
	a.winTitle = a.baseName() + " — dot!"
	a.cfg.HomeTourDone, p.cfg.HomeTourDone = true, true
	var ops op.Ops
	sz := image.Pt(1250, 930)
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: a.r.Source(), Now: time.Now(), Constraints: layout.Exact(sz), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		a.layoutWindow(gtx)
		a.r.Frame(&ops)
	}
	left, right := "Left concepts.dott", "Right examples.dott"
	var stamp time.Duration
	tap := func(title string) {
		t.Helper()
		b, _ := paneTabBounds(&a.r, title)
		if b.Empty() {
			t.Fatalf("missing %q tab", title)
		}
		at := b.Min.Add(b.Size().Div(2))
		for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
			stamp += 30 * time.Millisecond
			a.r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 3, Position: f32.Pt(float32(at.X), float32(at.Y)), Time: stamp})
			frame()
		}
	}
	frame()
	lb, ls := paneTabBounds(&a.r, left)
	rb, rs := paneTabBounds(&a.r, right)
	if lb.Empty() || rb.Empty() || lb.Max.Y != rb.Max.Y || lb.Max.X > rb.Min.X || ls || !rs {
		t.Fatalf("wide tabs: %v %t %v %t", lb, ls, rb, rs)
	}
	tap(left)
	if a.keysOff || !p.keysOff || a.paneActive || a.pane != p.App {
		t.Fatal("wide tab must only set active pane")
	}
	sz = image.Pt(540, 900)
	frame()
	tap(right)
	if !a.keysOff || p.keysOff || !a.paneActive || a.pane != p.App {
		t.Fatal("narrow tab did not switch to right")
	}
	tap(left)
	if a.keysOff || !p.keysOff || a.paneActive {
		t.Fatal("narrow tab did not switch back")
	}
}
