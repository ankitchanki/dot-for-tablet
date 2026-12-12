//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

// A slow first update check must not make Gio render again and again
// until the HTTP timeout. Its worker wakes the window when it completes.
func TestTabletUpdateCheckWakesOnce(t *testing.T) {
	now := time.Now()
	updates.Lock()
	started, checked, checking, newer := updates.started, updates.checked, updates.checking, updates.newer
	updates.started, updates.checked, updates.checking, updates.newer = now, time.Time{}, false, false
	updates.Unlock()
	defer func() {
		updates.Lock()
		updates.started, updates.checked, updates.checking, updates.newer = started, checked, checking, newer
		updates.Unlock()
	}()
	var a App
	var r input.Router
	wake := func(at time.Time) (time.Time, bool) {
		var ops op.Ops
		a.maybeCheckUpdate(layout.Context{Ops: &ops, Now: at, Source: r.Source()})
		r.Frame(&ops)
		return r.WakeupTime()
	}
	first := now.Add(updateFirst + time.Second)
	if at, ok := wake(now); !ok || !at.Equal(first) {
		t.Fatalf("no first check scheduled: %v, %v", at, ok)
	}
	updates.Lock()
	updates.checking = true
	updates.Unlock()
	for _, dt := range []time.Duration{-time.Millisecond, 0, time.Millisecond, 8 * time.Second} {
		if at, ok := wake(first.Add(dt)); ok {
			t.Errorf("pending network request asked for another frame at %v (offset %v)", at, dt)
		}
	}
}

// The intro plays smoothly, but the welcome screen, a spotlight, and the
// final tool all eventually stop. Reduced motion requires no transition.
func TestTabletTourSettles(t *testing.T) {
	wasOff := motionOff
	defer func() { motionOff = wasOff }()
	for _, off := range []bool{false, true} {
		motionOff = off
		for _, step := range []int{0, 2, 1} {
			k := newKeyApp(t, document.New())
			a := k.App
			a.tourUI = tourState{on: true, steps: tourSteps, step: step, dock: image.Rect(100, 20, 526, 64), style: image.Rect(40, 25, 240, 60)}
			var r input.Router
			start := time.Now()
			frame := func(el time.Duration) (time.Time, bool) {
				var ops op.Ops
				gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1280, 800)), Source: r.Source(), Now: start.Add(el)}
				a.tour(gtx)
				r.Frame(&ops)
				return r.WakeupTime()
			}
			// Consume the clickables' initial pointer-cancel events.
			frame(0)
			frame(time.Millisecond)
			at, wake := frame(2 * time.Millisecond)
			if !off && (!wake || !at.IsZero()) {
				t.Errorf("step %d: entrance wasn't scheduled on next frame", step)
			}
			if off && wake && (step != 1 || !at.Equal(start.Add(tourToolEvery))) {
				t.Errorf("step %d: motion off still animating: %v", step, at)
			}
			// Give the existing Next button time to finish its chosen-state ease.
			for i := 1; i <= 30; i++ {
				frame(time.Duration(i) * 16 * time.Millisecond)
			}
			end := 1600 * time.Millisecond
			if step == 1 {
				end = time.Duration(len(tourTools)) * tourToolEvery
			}
			if at, ok := frame(end - time.Millisecond); !off && (!ok || !at.IsZero()) {
				t.Errorf("step %d: early stop before end", step)
			}
			for _, dt := range []time.Duration{end, end + time.Millisecond, 14 * time.Second} {
				if at, wake := frame(dt); wake {
					t.Errorf("motion off=%v, step %d: idle still requesting redraw at %v", off, step, at)
					break
				}
			}
			if step == 1 && a.tourUI.tool != len(tourTools)-1 {
				t.Error("didn't stop on the last tool")
			}
		}
	}
}
