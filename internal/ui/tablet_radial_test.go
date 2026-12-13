//go:build tabletpreview

package ui

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dot/internal/canvas"
	"dot/internal/ink"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestTabletRadialBarrelRouteAndDrawingTools(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	clearPendingBarrelTest()
	defer clearPendingBarrelTest()
	defer tabletBarrelInbox.armed.Store(false)
	k := newPaletteApp(t)
	a := k.App
	a.home = false
	a.cfg.StylusSingleTap, a.cfg.StylusDoubleTap = "", "quick"
	old := lightTheme
	applyTheme(true, a.th)
	defer applyTheme(old, a.th)
	a.cv.SetTool(canvas.Pen)
	sz := image.Pt(1344, 756)
	since := time.Now()
	var ops op.Ops
	frame := func() {
		ops.Reset()
		since = since.Add(40 * time.Millisecond)
		g := C{Ops: &ops, Now: since, Source: k.r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(sz)}
		a.layoutWindow(g)
		a.pollTabletBarrel(g)
		a.tabletRadialView(g)
		k.r.Frame(&ops)
	}
	frame()
	anchor, nativeOffset := image.Pt(690, 365), image.Pt(0, 17)
	a.tabletRadialSetInset(nativeOffset)
	seq := int64(0)
	barrel := func(kind int, pt image.Point) {
		seq += 28
		tabletBarrelInbox.events <- barrelEvent{kind: kind, button: 32, device: 9, tick: seq, at: since, pos: pt.Add(nativeOffset)}
	}
	barrel(barrelPress, anchor)
	barrel(barrelRelease, anchor)
	frame()
	if a.tabletRadialOpen() {
		t.Fatal("one press activated double-press action")
	}
	barrel(barrelPress, anchor)
	barrel(barrelRelease, anchor)
	frame()
	if !a.tabletRadialOpen() || a.radial.anchor != anchor || a.radial.owner != a {
		t.Fatal("wheel was not anchored to native event position")
	}
	for range 4 {
		frame()
	}
	tap := func(at image.Point) {
		x := f32.Pt(float32(at.X), float32(at.Y))
		// The wheel must accept a stylus tip and swallow both events before ink.
		k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, PointerID: 4, Buttons: pointer.ButtonPrimary, Position: x, PenContact: true},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 4, Position: x, PenContact: true})
		frame()
		frame()
	}
	tap(radialAt(anchor, 46, -3*math.Pi/4))
	if a.radial.menu != radialNib {
		t.Fatalf("nib arc not opened: %d", a.radial.menu)
	}
	if out := os.Getenv("DOT_RADIAL_SNAP"); out != "" {
		win, err := headless.NewWindow(sz.X, sz.Y)
		if err != nil {
			t.Fatal(err)
		}
		defer win.Release()
		win.Frame(&ops)
		img := image.NewRGBA(image.Rectangle{Max: sz})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(out, "Dot_Tablet_S_Pen_Quick_Tools.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	tap(radialAt(anchor, 104, -math.Pi/2))
	if a.cv.PenStyle != ink.Fineliner || a.radial.menu != radialPenControls {
		t.Fatal("nib was not applied")
	}
	arc := func(i, n int) image.Point { return radialAt(anchor, 104, -math.Pi/2+.49*(float64(i)-float64(n-1)/2)) }
	tap(arc(2, 5))
	if a.radial.menu != radialWidth {
		t.Fatal("width arc not open")
	}
	tap(arc(2, 6))
	if abs(a.cv.PenWidth-.8) > .01 {
		t.Fatalf("width not applied: %g", a.cv.PenWidth)
	}
	tap(anchor)
	tap(arc(3, 5))
	if a.radial.menu != radialColor {
		t.Fatal("color arc not open")
	}
	colors := a.tabletRadialOptions(a, &a.radial)
	step := .49
	if len(colors) > 8 {
		step = .47
	}
	tap(radialAt(anchor, 104, -math.Pi/2+step*(1-float64(len(colors)-1)/2)))
	if dockColorKey(a.cv.PenColor) != dockColorKey(colors[1].swatch) {
		t.Fatal("color not applied")
	}
	tap(radialAt(anchor, 46, math.Pi/4))
	if a.cv.Tool != canvas.Eraser || a.radial.menu != radialEraser {
		t.Fatal("eraser wasn't selected")
	}
	tap(image.Pt(1100, 600))
	if a.tabletRadialOpen() || a.hist.CanUndo() {
		t.Fatalf("outside press: open=%v edited=%v", a.tabletRadialOpen(), a.hist.CanUndo())
	}
	a.barrelUI.tapButtons[1][0].Click()
	a.tabletBarrelSettingsClicks(C{})
	if a.tabletDoubleAction() != "" || a.cfg.StylusDoubleTap != "off" {
		t.Fatal("explicit Off did not override the shortcut default")
	}
}
func TestTabletRadialNearEdgeAndSmallViewport(t *testing.T) {
	for _, p := range []image.Point{{1, 1}, {1499, 1}, {1, 849}, {1499, 849}, {740, 400}} {
		sz := image.Pt(1500, 850)
		q := tabletRadialPivot(p, sz, 133)
		if !image.Rect(q.X-128, q.Y-128, q.X+128, q.Y+128).In(image.Rectangle{Max: sz}) {
			t.Fatalf("wheel clipped for nib %v at %v", p, q)
		}
	}
}
