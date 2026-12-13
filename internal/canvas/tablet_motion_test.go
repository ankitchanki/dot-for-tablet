//go:build tabletpreview

package canvas

import (
	"math"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

// Run the same end-of-document flick at several simulated display rates.
// The finger lifts 120 px from an edge, with enough speed to overshoot it.
func TestTabletFlickSettles(t *testing.T) {
	for _, hz := range []int{60, 90, 120} {
		for _, sign := range []float32{1, -1} {
			tt := newTouchTest(t)
			c, gtx := tt.c, tt.gtx
			var r input.Router
			gtx.Source = r.Source()
			tt.gtx = gtx
			edge := c.clampPanY(sign*1e6, marginDp*gtx.Metric.PxPerDp, float32(c.view.Y))
			c.pan.Y = edge - sign*120
			tt.finger(pointer.Press, 1, 500, 800, 0)
			c.gesture = gPan
			tt.finger(pointer.Drag, 1, 500, 800-sign*50, 16*time.Millisecond)
			tt.finger(pointer.Release, 1, 500, 800-sign*50, 5*time.Millisecond)
			r.Frame(gtx.Ops)
			if at, ok := r.WakeupTime(); !ok || !at.IsZero() {
				t.Errorf("%d Hz: no frame requested on release", hz)
			}
			start := c.now
			for i := 1; i <= hz; i++ {
				r.WakeupTime() // consume last frame's wake as the window would
				c.now = start.Add(time.Duration(i) * time.Second / time.Duration(hz))
				c.animate(gtx)
				c.updateTransform(gtx)
				r.Frame(gtx.Ops)
				if i == hz/10 {
					want := edge - sign*120*float32(math.Exp(-0.1/0.07))
					if math.Abs(float64(c.pan.Y-want)) > 0.1 {
						t.Errorf("%d Hz: after 100 ms pan %v, want %v", hz, c.pan.Y, want)
					}
				}
			}
			if _, ok := r.WakeupTime(); ok || c.scrolling || c.pan.Y != edge {
				t.Errorf("%d Hz: still moving after a second (pan=%v, target=%v, edge=%v)", hz, c.pan.Y, c.panTarget, edge)
			}
		}
	}
}

func TestTabletResizeDuringScroll(t *testing.T) {
	tt := newTouchTest(t)
	c := tt.c
	c.panTarget, c.scrolling = c.clampPanY(1e6, marginDp*tt.gtx.Metric.PxPerDp, float32(c.view.Y)), true
	c.view.Y *= 2
	for range 120 {
		c.now = c.now.Add(time.Second / 120)
		c.animate(tt.gtx)
		c.updateTransform(tt.gtx)
	}
	if c.scrolling || c.pan.Y != c.panTarget {
		t.Fatal("rotation stranded scroll target beyond new bounds")
	}
	c.scrolling, c.zooming = true, true
	c.SetDocument(document.New())
	if c.scrolling || c.zooming {
		t.Fatal("new document inherited old movement")
	}
}

func TestTabletFlickReleaseSpeed(t *testing.T) {
	// Preserve the old travel distance without launching the page faster
	// than the finger. Fixed times along the glide must agree across rates.
	for _, hz := range []int{60, 90, 120} {
		for _, sign := range []float32{1, -1} {
			tt := newTouchTest(t)
			c := tt.c
			c.contentH, c.pan.Y = 5000, 2000 // keep the test far from both edges
			tt.finger(pointer.Press, 1, 500, 800, 0)
			c.gesture = gPan
			for i := 1; i <= 5; i++ {
				tt.finger(pointer.Drag, 1, 500, 800-sign*40*float32(i), 16*time.Millisecond)
			}
			speed := -c.touchState().panVel.Y
			tt.finger(pointer.Release, 1, 500, 800-sign*200, 5*time.Millisecond)
			start, origin := c.now, c.pan.Y
			prev := speed
			for i := 1; i <= hz*6/10; i++ {
				before := c.pan.Y
				c.now = start.Add(time.Duration(i) * time.Second / time.Duration(hz))
				c.animate(tt.gtx)
				c.updateTransform(tt.gtx)
				v := (c.pan.Y - before) * float32(hz)
				if v*sign < 0 || v*sign > prev*sign+1 || (i == 1 && v/speed < 0.95) {
					t.Fatalf("%d Hz: speed jumped from %.1f to %.1f px/s on step %d", hz, prev, v, i)
				}
				if i == hz/10 {
					want := origin + speed*0.1*(1-0.1/(4*flickTime))
					if math.Abs(float64(c.pan.Y-want)) > 0.1 {
						t.Errorf("%d Hz: pan at 100 ms = %v, want %v", hz, c.pan.Y, want)
					}
				}
				prev = v
			}
			if c.scrolling || math.Abs(float64(c.pan.Y-origin-speed*flickTime)) > 0.1 {
				t.Errorf("%d Hz: wrong distance or lingering wake after 600 ms", hz)
			}
		}
	}
}

func TestTabletNoFlingFromPinchOrHorizontalJitter(t *testing.T) {
	tt := newTouchTest(t)
	c := tt.c
	c.touchState().penSeen = true
	tt.finger(pointer.Press, 1, 400, 900, 0)
	c.gesture = gPan
	tt.finger(pointer.Drag, 1, 400, 800, 16*time.Millisecond)
	tt.finger(pointer.Press, 2, 600, 800, time.Millisecond)
	tt.finger(pointer.Release, 1, 400, 800, time.Millisecond)
	tt.finger(pointer.Release, 2, 600, 800, time.Millisecond)
	if c.scrolling {
		t.Fatal("second finger inherited the first finger's flick velocity")
	}
	tt.finger(pointer.Press, 1, 400, 800, time.Second)
	c.gesture = gPan
	tt.finger(pointer.Drag, 1, 550, 798, 16*time.Millisecond)
	tt.finger(pointer.Release, 1, 550, 798, time.Millisecond)
	if c.scrolling {
		t.Fatal("horizontal swipe with two pixels of vertical jitter started vertical inertia")
	}
}

func TestTabletFlickTinyFrameAndPageJump(t *testing.T) {
	tt := newTouchTest(t)
	c := tt.c
	c.pan.Y = 200
	tt.finger(pointer.Press, 1, 500, 800, 0)
	c.gesture = gPan
	tt.finger(pointer.Drag, 1, 500, 750, 16*time.Millisecond)
	tt.finger(pointer.Release, 1, 500, 750, time.Millisecond)
	c.now = c.now.Add(time.Microsecond)
	c.animate(tt.gtx)
	if !c.scrolling || math.Abs(float64(c.pan.Y-200)) > 0.1 {
		t.Fatalf("a near-simultaneous frame jumped to %v", c.pan.Y)
	}
	before := c.pan.Y
	c.ScrollToPage(0)
	c.now = c.now.Add(16 * time.Millisecond)
	c.animate(tt.gtx)
	if want := before * float32(math.Exp(-0.016/0.07)); math.Abs(float64(c.pan.Y-want)) > 0.1 {
		t.Fatalf("page navigation inherited flick timing: pan %v, want %v", c.pan.Y, want)
	}
}

func TestTabletFlickUsesElapsedTimeAfterMissedFrame(t *testing.T) {
	for _, sign := range []float32{1, -1} {
		tt := newTouchTest(t)
		c := tt.c
		c.contentH, c.pan.Y, c.panTarget = 6000, 2500, 2500+sign*1200
		c.scrolling, c.flickLeft = true, 600*time.Millisecond
		start := c.lastFrame
		c.now = start.Add(200 * time.Millisecond)
		c.animate(tt.gtx)
		if want := 2500 + sign*1200*(1-float32(4)/9); math.Abs(float64(c.pan.Y-want)) > 0.1 || c.flickLeft != 400*time.Millisecond {
			t.Fatalf("200ms delayed frame leaves pan %v and %v remaining; want %v and 400ms", c.pan.Y, c.flickLeft, want)
		}
		c.now = start.Add(600 * time.Millisecond)
		c.animate(tt.gtx)
		if c.scrolling || c.pan.Y != c.panTarget {
			t.Fatal("flick didn't finish at its scheduled wall time")
		}
	}
}
