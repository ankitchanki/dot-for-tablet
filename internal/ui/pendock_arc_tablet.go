//go:build android || tabletpreview

package ui

import (
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"math"
	"time"
)

type dockArcHit struct {
	rect   image.Rectangle
	choice int
}

type dockArcInput struct {
	hits                 [12]dockArcHit
	n                    int
	pressed              bool
	dragged              bool
	owner                pointer.ID
	start                f32.Point
	lastAngle            float64
	offset               float64
	settleFrom, settleTo float64
	settleAt             time.Time
}

type dockArcGeometry struct {
	pivot              image.Point
	radius, half, step float64
	right              bool
}

func (g dockArcGeometry) at(radius, angle float64) f32.Point {
	x := radius * math.Cos(angle)
	if g.right {
		x = -x
	}
	return f32.Pt(float32(float64(g.pivot.X)+x), float32(float64(g.pivot.Y)+radius*math.Sin(angle)))
}
func (g dockArcGeometry) angle(p f32.Point) float64 {
	x, y := float64(p.X)-float64(g.pivot.X), float64(p.Y)-float64(g.pivot.Y)
	if g.right {
		x = -x
	}
	return math.Atan2(y, x)
}

func dockWheelClamp(v float64, n int) float64 { return max(0, min(v, float64(max(0, n-1)))) }

func (g dockArcGeometry) input(gtx C, s *dockArcInput, n int, circular bool, pick func(int)) {
	set := func(v float64) {
		if circular {
			if n > 0 {
				s.offset = math.Remainder(v, float64(n))
			}
		} else {
			s.offset = dockWheelClamp(v, n)
		}
	}
	if !s.settleAt.IsZero() {
		t := min(1, max(0, float64(gtx.Now.Sub(s.settleAt))/float64(120*time.Millisecond)))
		if motionOff || t >= 1 {
			set(s.settleTo)
			s.settleAt = time.Time{}
		} else {
			set(s.settleFrom + (s.settleTo-s.settleFrom)*(1-math.Pow(1-t, 3)))
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	settle := func() {
		to := math.Round(s.offset)
		if motionOff || gtx.Now.IsZero() || math.Abs(to-s.offset) < .01 {
			set(to)
			return
		}
		s.settleFrom, s.settleTo, s.settleAt = s.offset, to, gtx.Now
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -2048, Max: 2048}, ScrollX: pointer.ScrollRange{Min: -2048, Max: 2048}})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		switch e.Kind {
		case pointer.Press:
			if !s.pressed {
				s.settleAt = time.Time{}
				s.owner, s.pressed, s.dragged, s.start, s.lastAngle = e.PointerID, true, false, e.Position, g.angle(e.Position)
			}
		case pointer.Drag:
			if !s.pressed || s.owner != e.PointerID {
				continue
			}
			if !s.dragged && math.Hypot(float64(e.Position.X-s.start.X), float64(e.Position.Y-s.start.Y)) < float64(gtx.Dp(5)) {
				continue
			}
			curr := g.angle(e.Position)
			set(s.offset - math.Remainder(curr-s.lastAngle, 2*math.Pi)/g.step)
			s.lastAngle, s.dragged = curr, true
			gtx.Execute(pointer.GrabCmd{Tag: s, ID: s.owner})
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Release:
			if !s.pressed || s.owner != e.PointerID {
				continue
			}
			s.pressed = false
			if s.dragged {
				settle()
			} else if math.Hypot(float64(e.Position.X-s.start.X), float64(e.Position.Y-s.start.Y)) < float64(gtx.Dp(12)) {
				at := image.Pt(int(e.Position.X), int(e.Position.Y))
				for j := s.n - 1; j >= 0; j-- {
					if at.In(s.hits[j].rect) {
						pick(s.hits[j].choice)
						break
					}
				}
			}
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Cancel:
			if s.pressed {
				s.pressed = false
				settle()
			}
		case pointer.Scroll:
			d := e.Scroll.Y
			if d == 0 {
				d = e.Scroll.X
			}
			if d != 0 {
				s.settleAt = time.Time{}
				set(s.offset + float64(d)/float64(max(1, gtx.Dp(26))))
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
}

// A real semicircle anchored to the safe canvas edge. Input is tiled
// across the occupied annulus, not its large empty bounding rectangle.
func (g dockArcGeometry) band(gtx C, s *dockArcInput) {
	const parts = 30
	var p clip.Path
	p.Begin(gtx.Ops)
	for i := 0; i <= parts; i++ {
		theta := math.Pi * (float64(i)/parts - .5)
		pt := g.at(g.radius+g.half, theta)
		if i == 0 {
			p.MoveTo(pt)
		} else {
			p.LineTo(pt)
		}
	}
	for i := parts; i >= 0; i-- {
		p.LineTo(g.at(g.radius-g.half, math.Pi*(float64(i)/parts-.5)))
	}
	p.Close()
	path := p.End()
	paint.FillShape(gtx.Ops, cSurface, clip.Outline{Path: path}.Op())
	paint.FillShape(gtx.Ops, cBorder, clip.Stroke{Path: path, Width: 1}.Op())
	r0, r1 := g.radius-g.half, g.radius+g.half
	ystep := max(1, gtx.Dp(5))
	// Sample at the center of each narrow band for bounded hit-test cost.
	for y := int(-r1); y < int(r1); y += ystep {
		v := float64(y) + float64(ystep)*.5
		in := math.Sqrt(max(0, r0*r0-v*v))
		out := math.Sqrt(max(0, r1*r1-v*v))
		x0, x1 := int(math.Floor(in)), int(math.Ceil(out))
		if g.right {
			x0, x1 = -x1, -x0
		}
		r := image.Rect(g.pivot.X+x0, g.pivot.Y+y, g.pivot.X+x1, g.pivot.Y+min(y+ystep, int(r1)))
		if r.Empty() {
			continue
		}
		c := clip.Rect(r).Push(gtx.Ops)
		event.Op(gtx.Ops, s)
		c.Pop()
	}
}
