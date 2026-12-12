//go:build tabletpreview

package ui

import (
	"image"
	"math"
	"testing"
	"time"

	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestTabletZoomPillNativeStylusAndFingerRouting(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	a.cfg.TabletLayout.AlwaysZoom = true
	var router input.Router
	now := time.Now()
	frame := func() {
		now = now.Add(16 * time.Millisecond)
		var ops op.Ops
		g := C{Ops: &ops, Now: now, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1000, 800))}
		drainBlocker(g)
		a.handleClicks(g)
		a.canvasArea(g)
		router.Frame(&ops)
	}
	frame()
	zoom := a.cv.Zoom
	queue := func(e pointer.Event) {
		e.Time = time.Duration(now.UnixNano())
		router.Queue(e)
		frame()
	}
	point := func(label string) f32.Point {
		t.Helper()
		var visit func([]input.SemanticNode) image.Rectangle
		visit = func(nodes []input.SemanticNode) image.Rectangle {
			for _, n := range nodes {
				if n.Desc.Description == label {
					return n.Desc.Bounds
				}
				if b := visit(n.Children); !b.Empty() {
					return b
				}
			}
			return image.Rectangle{}
		}
		b := visit(router.AppendSemantics(nil))
		if b.Empty() {
			t.Fatalf("missing %s", label)
		}
		return f32.Pt(float32((b.Min.X+b.Max.X)/2), float32((b.Min.Y+b.Max.Y)/2))
	}
	check := func(label string, stylus, hoverBefore bool, id pointer.ID, factor float32) {
		t.Helper()
		at := point(label)
		tip := pointer.Event{Source: pointer.Touch, PointerID: id, Kind: pointer.Press, Position: at}
		if stylus {
			// Android uses an independent high-bit pointer ID for lifted
			// hover, and routes tip presses as primary mouse events for ink.
			if hoverBefore {
				hover := pointer.Event{Source: pointer.Mouse, PointerID: id | 0x8000, PenHover: true, Kind: pointer.Move, Position: at}
				queue(hover)
				hover.Kind = pointer.Leave
				queue(hover)
			}
			tip.Source, tip.Buttons, tip.PenContact = pointer.Mouse, pointer.ButtonPrimary, true
		}
		queue(tip)
		tip.Kind, tip.Buttons = pointer.Release, 0
		queue(tip)
		for range 16 {
			frame()
		}
		zoom *= factor
		if math.Abs(float64(a.cv.Zoom-zoom)) > .001 || a.doc.Dirty || len(a.doc.Pages[0].TopLayer().Items) != 0 {
			t.Fatalf("%s stylus=%v: zoom %.4f, want %.4f; dirty=%v", label, stylus, a.cv.Zoom, zoom, a.doc.Dirty)
		}
	}
	check("Zoom in", true, false, 3, 1.2)   // direct first press without hover
	check("Zoom in", true, true, 3, 1.2)    // native ID reused on the same control
	check("Zoom out", true, true, 5, 1/1.2) // fresh tip pointer ID after hover
	check("Zoom out", true, true, 5, 1/1.2)
	check("Zoom in", false, false, 3, 1.2)
	check("Zoom out", false, false, 3, 1/1.2)
}

func TestTabletHomeSettingsNativeStylus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newKeyApp(t, document.New()).App
	a.home, a.cfg.HomeTourDone = true, true
	a.winTitle = "Home — dot!"
	a.cfg.TabletGuideSeen, a.cfg.NoUpdateCheck = true, true
	originalTheme := lightTheme
	t.Cleanup(func() { applyTheme(originalTheme, a.th) })
	applyTheme(false, a.th)
	var r input.Router
	now := time.Now()
	themeOnly := false
	frame := func() {
		now = now.Add(16 * time.Millisecond)
		var ops op.Ops
		g := C{Ops: &ops, Now: now, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1080, 760))}
		if !themeOnly {
			a.layout(g)
		} else {
			// Render the real Settings Theme switch on its own; the Theme
			// control does not yet expose the labels in Gio's hit tree.
			a.settingsClicks(g)
			segmented(g, a, []segment{{&a.settingsUI.dark, "Dark", !lightTheme}, {&a.settingsUI.light, "Light", lightTheme}})
		}
		r.Frame(&ops)
	}
	send := func(e pointer.Event) {
		e.Time = time.Duration(now.UnixNano())
		r.Queue(e)
		frame()
	}
	tap := func(at f32.Point) {
		hover := pointer.Event{Position: at, Source: pointer.Mouse, PointerID: 0x8001, PenHover: true, Kind: pointer.Move}
		send(hover)
		hover.Kind = pointer.Leave
		send(hover)
		tip := pointer.Event{Position: at, Source: pointer.Mouse, PointerID: 1, PenContact: true, Kind: pointer.Press, Buttons: pointer.ButtonPrimary}
		send(tip)
		tip.Kind, tip.Buttons = pointer.Release, 0
		send(tip)
		frame()
	}
	frame()
	b := a.homeRect("settings-shortcut")
	if b.Empty() {
		t.Fatal("missing Home Settings shortcut")
	}
	mid := b.Min.Add(b.Size().Div(2))
	tap(f32.Pt(float32(mid.X), float32(mid.Y)))
	if !a.settingsUI.on {
		t.Fatal("S Pen did not open Home Settings")
	}
	themeOnly = true
	frame()
	tap(f32.Pt(75, 16))
	if !lightTheme {
		t.Fatal("S Pen did not select Light")
	}
	tap(f32.Pt(22, 16))
	if lightTheme {
		t.Fatal("S Pen did not select Dark")
	}
	tap(f32.Pt(75, 16))
	if !lightTheme || a.doc.Dirty {
		t.Fatal("repeated S Pen theme change failed or added ink")
	}
}
