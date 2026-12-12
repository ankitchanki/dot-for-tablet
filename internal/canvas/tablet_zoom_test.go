//go:build tabletpreview

package canvas

import (
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// Android delivers one event per finger, including historical positions.
// Anchor the content under the initial midpoint to the moving midpoint.
func TestTabletZoomPinchAnchor(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Tool = Hand
	c.pan.Y = 300
	frame()
	event := func(kind pointer.Kind, id pointer.ID, x, y float32) pointer.Event {
		return pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: id, Position: f32.Pt(x, y), Time: time.Duration(c.frame) * time.Second / 60}
	}
	origin := c.toDoc(f32.Pt(500, 800))
	z := c.Zoom
	frame(event(pointer.Press, 1, 400, 800), event(pointer.Press, 2, 600, 800))
	frame(event(pointer.Move, 1, 350, 860), event(pointer.Move, 2, 750, 860))
	if math.Abs(float64(c.Zoom/z-2)) > .0001 {
		t.Fatalf("zoom: %v, want %v", c.Zoom, 2*z)
	}
	drift := hypot(c.off.Add(origin.Mul(c.scale)).Sub(f32.Pt(550, 860)))
	t.Logf("moving pinch drift %.4f px", drift)
	if drift > 0.05 {
		t.Errorf("pinch drifted by %.4f px", drift)
	}
	frame(event(pointer.Move, 1, 400, 800), event(pointer.Move, 2, 600, 800))
	if d := hypot(c.off.Add(origin.Mul(c.scale)).Sub(f32.Pt(500, 800))); d > .05 {
		t.Errorf("reverse pinch drifted %.4f px", d)
	}
	// A cancelled stream has no pointer ID or source in Gio.
	frame(pointer.Event{Kind: pointer.Cancel})
	if c.fingers.pinching || len(c.fingers.order) != 0 || c.gesture != gNone {
		t.Fatalf("cancel left %d active fingers", len(c.fingers.order))
	}
	frame(event(pointer.Press, 3, 500, 800))
	if c.gesture != gPan {
		t.Fatal("next touch was misread as a pinch")
	}
}

func TestTabletZoomDoesNotUndo(t *testing.T) {
	tt := newTouchTest(t)
	undo := 0
	tt.c.OnUndo = func() { undo++ }
	z := tt.c.Zoom
	for i, dx := range []float32{1, 18} {
		tt.finger(pointer.Press, 1, 400, 800, time.Second)
		tt.finger(pointer.Press, 2, 600, 800, time.Millisecond)
		tt.finger(pointer.Drag, 2, 600+dx, 800, 20*time.Millisecond)
		tt.finger(pointer.Release, 2, 600+dx, 800, 20*time.Millisecond)
		tt.finger(pointer.Release, 1, 400, 800, 20*time.Millisecond)
		if (i == 0 && tt.c.Zoom != z) || (i == 1 && tt.c.Zoom <= z) || undo != 1 {
			t.Errorf("movement %.0f px: zoom %.5f, undo %d", dx, tt.c.Zoom, undo)
		}
	}
}

func TestTabletZoomToolbar(t *testing.T) {
	for _, hz := range []int{60, 90, 120} {
		tt := newTouchTest(t)
		c := tt.c
		c.pan.Y = 400
		c.updateTransform(tt.gtx)
		c.scrollTo(1000)
		c.flickLeft = 500 * time.Millisecond
		anchor := c.toDoc(c.center())
		z := c.Zoom
		for _, f := range []float32{1.2, 1 / 1.2} {
			c.ZoomBy(f)
			start := c.now
			prev := c.Zoom
			var last, drift float32
			i := 0
			for c.zooming && i < hz {
				i++
				c.now = start.Add(time.Duration(i) * time.Second / time.Duration(hz))
				c.animate(tt.gtx)
				c.updateTransform(tt.gtx)
				last = (c.Zoom/prev - 1) * 800
				if (f-1)*last < 0 {
					t.Fatalf("%d Hz: reversed direction", hz)
				}
				prev = c.Zoom
				drift = max(drift, hypot(c.off.Add(anchor.Mul(c.scale)).Sub(c.center())))
			}
			z *= f
			t.Logf("%d Hz ×%.3f: %d frames, %.1f ms, last step %+.4f px at 800 px, max drift %.4f px", hz, f, i, c.now.Sub(start).Seconds()*1000, last, drift)
			if c.scrolling || c.flickLeft > 0 || drift > .05 || c.zooming || math.Abs(float64(z-c.Zoom)) > .0001 || math.Abs(float64(last)) > .1 || c.now.Sub(start) > 240*time.Millisecond {
				t.Errorf("%d Hz: unstable toolbar zoom", hz)
			}
		}
	}
}

func TestTabletZoomReversal(t *testing.T) {
	tt := newTouchTest(t)
	c := tt.c
	c.ZoomBy(1.2)
	c.ZoomBy(1.2)
	c.now = c.now.Add(16 * time.Millisecond)
	c.animate(tt.gtx)
	c.updateTransform(tt.gtx)
	before := c.Zoom
	c.ZoomBy(1 / 1.2)
	c.now = c.now.Add(16 * time.Millisecond)
	c.animate(tt.gtx)
	if c.Zoom >= before {
		t.Fatalf("minus after rapid plus presses kept zooming in: %.4f -> %.4f", before, c.Zoom)
	}
}

func TestTabletZoomInkReuse(t *testing.T) {
	tt := newTouchTest(t)
	c := tt.c
	p := c.Doc.Pages[0]
	p.Background.Type = "pdf"
	p.Touch()
	c.scale = 1.01
	cache := c.syncPage(p)
	chunk := cache.chunks[0]
	c.ZoomBy(1 / 1.2)
	rerecords := 0
	for i := range 21 {
		c.scale = .99 + float32(i%2)*.02
		if next := c.syncPage(p).chunks[0]; next != chunk {
			rerecords++
			chunk = next
		}
	}
	c.zooming = false
	if next := c.syncPage(p); next.lod != lodFor(c.scale) {
		t.Fatal("did not refresh ink on settle")
	}
	if rerecords > 0 {
		t.Fatalf("re-recorded unchanged annotation %d times during zoom", rerecords)
	}
}

func TestTabletZoomPanningAtLimit(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Tool = Hand
	c.Zoom = maxZoom
	c.pan.Y = 400
	frame()
	event := func(kind pointer.Kind, id pointer.ID, x float32) pointer.Event {
		return pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: id, Position: f32.Pt(x, 800), Time: time.Duration(c.frame) * time.Second / 60}
	}
	frame(event(pointer.Press, 1, 400), event(pointer.Press, 2, 600))
	p := c.pan
	frame(event(pointer.Move, 1, 350), event(pointer.Move, 2, 550))
	if c.Zoom != maxZoom || c.pan != p.Add(f32.Pt(50, 0)) {
		t.Fatalf("pure pan changed zoom/offset: %.4f, %v", c.Zoom, c.pan)
	}
	frame(event(pointer.Move, 1, 375), event(pointer.Move, 2, 525))
	if c.Zoom != maxZoom*.75 {
		t.Fatalf("zoom stuck at boundary %v", c.Zoom)
	}
}
