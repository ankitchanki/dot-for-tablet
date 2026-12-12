//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/settings"
)

// Drive the real widgets with finger events through Gio's input router.
func penDockTestFrames(size image.Point, layoutFrame func(C)) (func(), func(int, int)) {
	return penDockTestFramesWithRouter(new(input.Router), size, layoutFrame)
}

func penDockTestFramesWithRouter(r *input.Router, size image.Point, layoutFrame func(C)) (func(), func(int, int)) {
	var ops op.Ops
	now := time.Now()
	frame := func() {
		ops.Reset()
		now = now.Add(time.Second / 60)
		layoutFrame(C{Ops: &ops, Now: now, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)})
		r.Frame(&ops)
	}
	tap := func(x, y int) {
		for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
			r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(float32(x), float32(y)), Time: time.Duration(now.UnixNano())})
			frame()
		}
		frame()
	}
	frame()
	return frame, tap
}

func TestPenDockOptIn(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newKeyApp(t, document.New()).App
	if a.cfg.PenDock || a.penDockAvailable(C{}) {
		t.Fatal("PenDock must start off")
	}
	var size image.Point
	frame, tap := penDockTestFrames(image.Pt(420, 120), func(gtx C) {
		gtx.Constraints.Min = image.Point{}
		a.penDockSettingsClicks(gtx)
		size = a.penDockControls(gtx).Size
	})
	tap(28, size.Y/2)
	if !a.penDock.guide || a.cfg.PenDock || a.doc.Dirty {
		t.Fatal("Preview should work without enabling or drawing")
	}
	if !a.penDockKey(key.Event{State: key.Press, Name: key.NameEscape}) || a.penDock.guide {
		t.Fatal("Escape must close only the guide")
	}
	tap(size.X-18, size.Y/2)
	if !a.cfg.PenDock || !settings.Load().PenDock {
		t.Fatal("setting didn't persist")
	}
	tap(size.X-18, size.Y/2)
	if a.cfg.PenDock || settings.Load().PenDock {
		t.Fatal("setting didn't turn off")
	}
	tap(size.X-18, size.Y/2)
	a.resetSettings()
	frame()
	if a.cfg.PenDock || a.penDock.enabled.Value || settings.Load().PenDock {
		t.Fatal("Reset settings kept PenDock")
	}
}

func TestPenDockTouch(t *testing.T) {
	k := newKeyApp(t, document.New())
	a := k.App
	a.cfg.PenDock = true
	a.cv.SetTool(canvas.Hand)
	frame, tap := penDockTestFrames(image.Pt(800, 800), func(gtx C) {
		drainBlocker(gtx)
		a.canvasArea(gtx)
	})
	// Six actions, each 44 units high, centred vertically on the left.
	hit := func(i int) { tap(38, 400-3*44+22+44*i) }
	hit(dockPen)
	if a.cv.Tool != canvas.Pen || a.showStyle {
		t.Fatal("Pen did not select the native pen")
	}
	hit(dockHighlight)
	if a.cv.Tool != canvas.Highlighter {
		t.Fatal("highlighter")
	}
	hit(dockErase)
	if a.cv.Tool != canvas.Eraser {
		t.Fatal("eraser")
	}
	if a.doc.Dirty {
		t.Fatal("a tap reached the paper")
	}
	a.hist.Do(a.doc, &document.InsertPage{Index: 1, Page: document.New().Pages[0]})
	hit(dockUndo)
	if len(a.doc.Pages) != 1 {
		t.Fatal("Undo didn't restore the page count")
	}
	hit(dockRedo)
	if len(a.doc.Pages) != 2 {
		t.Fatal("Redo didn't restore the new page")
	}
	hit(dockHide)
	if !a.penDock.collapsed {
		t.Fatal("dock did not collapse")
	}
	tap(38, 400)
	if a.penDock.collapsed {
		t.Fatal("three dots did not restore dock")
	}
	hit(dockPen)
	hit(dockPen)
	if a.showStyle || !a.penDock.wheel.open {
		t.Fatal("second pen tap should open the native crescent, not the style panel")
	}
	a.penDock.wheel.open = false
	frame()
	a.settingsUI.over = true
	if a.penDockAvailable(C{}) {
		t.Fatal("dock active under Settings")
	}
	a.settingsUI.over = false
	a.home = true
	if a.penDockAvailable(C{}) {
		t.Fatal("dock active on Home")
	}
}

func TestPenDockShortPane(t *testing.T) {
	gtx := C{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(650, 325))}
	if axis, r := penDockPlacement(gtx); axis != layout.Horizontal || r.Empty() {
		t.Fatal("short pane should rotate the dock")
	}
	gtx.Constraints = layout.Exact(image.Pt(180, 40))
	if _, r := penDockPlacement(gtx); !r.Empty() {
		t.Fatal("tiny pane should keep its paper clear")
	}
}
