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
