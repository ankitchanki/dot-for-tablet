//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

func TestPenDockGuideStopsAndRespectsMotion(t *testing.T) {
	var s penDockGuideState
	base := time.Unix(100, 0)
	for i := range penDockSteps {
		step, f, running := s.phase(base.Add(time.Duration(i)*penDockBeat), false)
		if step != i || f != 0 || !running {
			t.Fatalf("step %d: %d %f %t", i, step, f, running)
		}
	}
	end := base.Add(time.Duration(len(penDockSteps)) * penDockBeat)
	if step, f, running := s.phase(end, false); running || step != len(penDockSteps)-1 || f != 1 {
		t.Fatal("guide did not settle")
	}
	s = penDockGuideState{step: 2}
	if step, _, running := s.phase(end, true); running || step != 2 || !s.start.IsZero() {
		t.Fatal("reduced motion started a timer")
	}
}

func TestPenDockGuidePreviewIsReadOnly(t *testing.T) {
	old := motionOff
	defer func() { motionOff = old }()
	motionOff = false
	k := newKeyApp(t, document.New())
	a := k.App
	p := &a.penDock
	p.guide = true
	a.home = true
	a.settingsUI.on = true
	start := time.Unix(100, 0)
	tool, edits := a.cv.Tool, a.doc.Edits
	frame := func(now time.Time, size image.Point) {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now, Constraints: layout.Exact(size), Source: k.r.Source()}
		drainBlocker(gtx)
		a.showPenDockGuide(gtx)
		k.r.Frame(&ops)
	}
	size := image.Pt(1000, 620)
	frame(start, size)
	if at, ok := k.r.WakeupTime(); !ok || !at.IsZero() {
		t.Fatal("animation should request the next display frame, not a timer")
	}
	for i := range penDockSteps {
		frame(start.Add(time.Duration(i)*penDockBeat+time.Second), size)
		k.r.WakeupTime()
	}
	now := start.Add(time.Minute)
	frame(now, size)
	if _, ok := k.r.WakeupTime(); ok {
		t.Fatal("idle preview still requests frames")
	}
	p.replay.Click()
	frame(now, size)
	if p.start != now {
		t.Fatal("replay did not reset the clock")
	}
	motionOff = true
	p.replay.Click()
	frame(now, image.Pt(300, 220))
	if p.step != 1 {
		t.Fatal("Next did not advance the static guide")
	}
	if a.cv.Tool != tool || a.doc.Edits != edits || a.cfg.PenDock || !p.guide {
		t.Fatal("preview affected the notebook or enabled the dock")
	}
	tap := func(x, y float32) {
		for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
			k.r.Queue(pointer.Event{Source: pointer.Touch, Kind: kind, Position: f32.Pt(x, y)})
			frame(now, size)
		}
		frame(now, size)
	}
	frame(now, size)
	tap(500, 310)
	if !p.guide {
		t.Fatal("preview tapped through to the backdrop")
	}
	tap(20, 20)
	if p.guide || !a.settingsUI.on {
		t.Fatal("outside tap did not return to Settings")
	}
}
