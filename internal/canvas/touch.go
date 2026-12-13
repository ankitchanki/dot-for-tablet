package canvas

import (
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
)

// Tablet gestures, for fingers and the pen. Only used where touchUI is set
// (Android); a desktop's touch screen keeps the behaviour it has always had.
// On Android a pen arrives as a Mouse pointer and a finger as a Touch.
//
//   - In the tablet app fingers navigate from the first touch; they never
//     ink, erase or place annotations. Android reports an active stylus
//     separately, so its first contact can write even without hover.
//   - Palm rejection: while the pen is down, and briefly after, touches are
//     ignored, so a hand resting on the screen neither writes nor pans.
//   - Two fingers pinch to zoom around their middle and move the page; a
//     second finger cancels the stroke the first one had begun.
//   - A quick tap with two fingers undoes; with three, redoes.
//   - A navigation flick keeps the page scrolling, slowing down, with either
//     a finger or a stylus in Hand mode.
//   - The pen's eraser end erases, whatever the tool.

const (
	palmAfterPen = 400 * time.Millisecond // touches ignored this long after the pen lifts
	tapMax       = 300 * time.Millisecond // a multi-finger tap is quicker than this…
	tapSlop      = 12                     // …and moves less than this (dp)
	flickMin     = 400                    // px/s: slower releases don't glide
	flickTime    = 0.3                    // s: how far a flick glides, as time at its speed
	flickIdle    = 80 * time.Millisecond  // stopped before lifting: no fling
)

type touchState struct {
	touches map[pointer.ID]f32.Point
	order   []pointer.ID // fingers in the order they came down

	pinching     bool
	pinchMoved   bool
	pinchPending bool
	dist         float32
	mid          f32.Point

	// A tap with several fingers: when the first came down, how many came
	// down in all, and how far they moved.
	tapStart time.Duration
	tapMost  int
	tapMoved float32

	penSeen bool          // a pen has written here: fingers move the page
	penDown bool          // the pen is touching now
	penUp   time.Duration // when it last lifted
	erasing bool          // the pen's eraser end is down: the tool it replaced is in tool
	tool    Tool          // the tool the eraser end replaced

	panVelocity
}

type panVelocity struct {
	panAt  f32.Point
	panT   time.Duration
	panVel f32.Point
}

func (v *panVelocity) reset(at f32.Point, now time.Duration) {
	*v = panVelocity{panAt: at, panT: now}
}

func (v *panVelocity) sample(e pointer.Event) {
	if e.Time <= v.panT {
		return
	}
	dt := float32((e.Time - v.panT).Seconds())
	next := e.Position.Sub(v.panAt).Mul(1 / dt)
	v.panVel = v.panVel.Mul(0.4).Add(next.Mul(0.6))
	v.panAt, v.panT = e.Position, e.Time
}

type stylusPan struct {
	panVelocity
	id     pointer.ID
	active bool
}

func (p stylusPan) owns(e pointer.Event) bool {
	return p.active && e.PenContact && !e.PenHover && p.id == e.PointerID
}

// beginPan is reached only after the canvas has chosen navigation instead
// of ink, erase, or selection. A mouse drag still stops immediately.
func (c *Canvas) beginPan(e pointer.Event) {
	c.gesture, c.panLast = gPan, e.Position
	if tabletScroll {
		c.penPan = stylusPan{}
		if e.PenContact && !e.PenHover {
			c.penPan = stylusPan{id: e.PointerID, active: true}
			c.penPan.reset(e.Position, e.Time)
		}
	}
}

func (c *Canvas) touchState() *touchState {
	if c.fingers == nil {
		c.fingers = &touchState{touches: map[pointer.ID]f32.Point{}}
	}
	return c.fingers
}

// The Android tablet app always treats a finger as navigation. Keep the
// original touch behavior only for non-tablet targets of the shared canvas.
func (c *Canvas) fingerWrites() bool {
	return touchUI && !tabletScroll && !c.touchState().penSeen
}

// touch takes a pointer event first, and reports whether it was used up
// here (then the canvas mustn't also act on it).
func (c *Canvas) touch(gtx layout.Context, e pointer.Event) bool {
	t := c.touchState()
	// Gio resets an entire stream with one Cancel (no source or ID).
	if tabletScroll && e.Kind == pointer.Cancel {
		t.clearTouches()
	} else if tabletScroll && t.pinchPending && (e.Source != pointer.Touch || e.Kind == pointer.Press || e.Kind == pointer.Release) {
		c.flushPinch(gtx) // finish the previous finger pair before it changes
	}
	if e.Source != pointer.Touch {
		c.pen(e, t)
		return false
	}
	// Palm rejection.
	if t.penDown || (t.penUp != 0 && e.Time-t.penUp < palmAfterPen) {
		if e.Kind == pointer.Release || e.Kind == pointer.Cancel {
			t.forget(e.PointerID)
		}
		return true
	}
	switch e.Kind {
	case pointer.Press:
		if _, ok := t.touches[e.PointerID]; !ok {
			t.order = append(t.order, e.PointerID)
		}
		t.touches[e.PointerID] = e.Position
		if len(t.order) == 1 {
			t.pinchMoved = false
			t.tapStart, t.tapMost, t.tapMoved = e.Time, 1, 0
			t.reset(e.Position, e.Time)
		}
		t.tapMost = max(t.tapMost, len(t.order))
		if len(t.order) >= 2 && !t.pinching {
			t.pinching = true
			t.dist, t.mid = t.measure()
			if c.gesture == gInk { // the first finger's stroke was the start of a pinch
				c.live = nil
			}
			c.gesture, c.zooming, c.scrolling = gNone, false, false
			return true
		}
		return t.pinching
	case pointer.Drag, pointer.Move:
		old, ok := t.touches[e.PointerID]
		if !ok {
			return false
		}
		t.touches[e.PointerID] = e.Position
		t.tapMoved += hypot(e.Position.Sub(old)) / gtx.Metric.PxPerDp
		if !t.pinching {
			if c.gesture == gPan {
				t.sample(e)
			}
			return false
		}
		if tabletScroll {
			t.pinchPending = true
			return true
		}
		dist, mid := t.measure()
		if t.dist > 0 && dist > 0 {
			c.zoomAt(mid, dist/t.dist)
		}
		c.pan = c.pan.Sub(mid.Sub(t.mid))
		t.dist, t.mid = dist, mid
		c.updateTransform(gtx)
		return true
	case pointer.Release, pointer.Cancel:
		t.forget(e.PointerID)
		if len(t.order) == 0 && e.Kind == pointer.Release && t.tapMost >= 2 && !t.pinchMoved &&
			e.Time-t.tapStart < tapMax && t.tapMoved < tapSlop*float32(t.tapMost) {
			t.pinching = false
			c.gesture = gNone
			if t.tapMost == 2 && c.OnUndo != nil {
				c.OnUndo()
			} else if t.tapMost == 3 && c.OnRedo != nil {
				c.OnRedo()
			}
			return true
		}
		if !t.pinching {
			if e.Kind == pointer.Release && c.gesture == gPan && len(t.order) == 0 {
				c.startPanFlick(gtx, t.panVelocity, e.Time)
			}
			return false
		}
		if len(t.order) < 2 {
			t.pinching = false
			c.gesture = gNone
			if len(t.order) == 1 && (!c.fingerWrites() || tabletScroll && c.Tool == Hand) {
				c.gesture, c.panLast = gPan, t.touches[t.order[0]]
				if tabletScroll {
					// The remaining finger must not inherit pre-pinch speed.
					t.reset(c.panLast, e.Time)
				}
			}
		} else {
			t.dist, t.mid = t.measure()
		}
		return true
	}
	return false
}

// Android reports the two fingers separately. Apply their final positions
// together, once per frame, so a pure pan at a zoom limit isn't clipped as
// a zoom in followed by a zoom out.
func (c *Canvas) flushPinch(gtx layout.Context) {
	t := c.fingers
	if t == nil || !t.pinchPending {
		return
	}
	t.pinchPending = false
	dist, mid := t.measure()
	// Don't zoom on a wobbly two-finger tap. Once a pinch starts
	// it can never also be the two-finger undo shortcut.
	slop := 2 * gtx.Metric.PxPerDp
	if !t.pinchMoved && float32(math.Abs(float64(dist-t.dist))) < slop && hypot(mid.Sub(t.mid)) < slop {
		return
	}
	t.pinchMoved = true
	// Scale around the old midpoint; translate that anchor to
	// the new midpoint once. Bound the ratio at a finger crossing.
	minSpan := tapSlop * gtx.Metric.PxPerDp
	if dist != t.dist {
		c.zoomAt(t.mid, max(dist, minSpan)/max(t.dist, minSpan))
	}
	c.pan = c.pan.Sub(mid.Sub(t.mid))
	t.dist, t.mid = dist, mid
	c.updateTransform(gtx)
}

// startPanFlick applies the same release physics to finger and stylus
// navigation. A zoomed PDF also permits a clearly horizontal fling; a
// sideways wobble must not give vertical inertia to fitted pages.
func (c *Canvas) startPanFlick(gtx layout.Context, v panVelocity, now time.Duration) {
	if now < v.panT || now-v.panT >= flickIdle {
		return
	}
	vx, vy := v.panVel.X, v.panVel.Y
	if tabletScroll {
		margin := marginDp * gtx.Metric.PxPerDp
		if c.reader != nil && c.contentW*c.scale > float32(c.view.X) &&
			math.Abs(float64(vx)) > flickMin && math.Abs(float64(vx)) > 1.4*math.Abs(float64(vy)) {
			target := c.clampPanX(c.pan.X-vx*flickTime, margin, float32(c.view.X))
			if seconds := (c.pan.X - target) / vx; seconds > 0 {
				c.scrollTo(c.pan.Y)
				c.flickXTarget = target
				c.flickXLeft = max(time.Nanosecond, time.Duration(2*float64(seconds)*float64(time.Second)))
				gtx.Execute(op.InvalidateCmd{})
			}
			return
		}
		if math.Abs(float64(vy)) <= flickMin {
			return
		}
		c.scrollTo(c.clampPanY(c.pan.Y-vy*flickTime, margin, float32(c.view.Y)))
		// The ordinary 70 ms ease would launch a 300 ms target at
		// over four times the measured speed. Decelerate from release
		// speed instead. Very close to an edge the ordinary ease is slower.
		if seconds := (c.pan.Y - c.panTarget) / vy; seconds > scrollDecay {
			c.flickLeft = time.Duration(2 * float64(seconds) * float64(time.Second))
		}
	} else {
		if hypot(v.panVel) <= flickMin {
			return
		}
		c.scrollTo(c.pan.Y - vy*flickTime)
	}
	// This frame's animation pass precedes event handling.
	gtx.Execute(op.InvalidateCmd{})
}

// pen notes what the pen is doing, for palm rejection, and swaps in the
// eraser while its eraser end is down.
func (c *Canvas) pen(e pointer.Event, t *touchState) {
	switch e.Kind {
	case pointer.Press:
		t.penSeen, t.penDown = true, true
		for id := range t.touches { // a hand already down is a palm now
			t.forget(id)
		}
		t.pinching = false
		if c.Input != nil && c.Input.EraserAt(e.Time) && !t.erasing {
			t.erasing, t.tool = true, c.Tool
			c.Tool = Eraser
		}
	case pointer.Release, pointer.Cancel:
		t.penDown, t.penUp = false, e.Time
		if t.erasing { // finishing the stroke goes by the gesture, not the tool
			t.erasing = false
			c.Tool = t.tool
		}
	}
}

func (t *touchState) clearTouches() {
	clear(t.touches)
	t.order = t.order[:0]
	t.pinching, t.pinchMoved, t.pinchPending, t.tapMost = false, false, false, 0
}

func (t *touchState) forget(id pointer.ID) {
	delete(t.touches, id)
	for i, o := range t.order {
		if o == id {
			t.order = append(t.order[:i], t.order[i+1:]...)
			break
		}
	}
}

// measure is the distance between the first two fingers and their midpoint.
func (t *touchState) measure() (float32, f32.Point) {
	a, b := t.touches[t.order[0]], t.touches[t.order[1]]
	d := b.Sub(a)
	return float32(math.Hypot(float64(d.X), float64(d.Y))), a.Add(b).Mul(0.5)
}
