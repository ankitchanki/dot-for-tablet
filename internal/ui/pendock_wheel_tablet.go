//go:build android || tabletpreview

package ui

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"dot/internal/canvas"
	"dot/internal/ink"
)

const dockWheelNone = -1

const (
	dockWheelNib = iota
	dockWheelSize
	dockWheelColor
	dockWheelPresets
	dockWheelClose
)

const (
	dockWidthDown  = -2
	dockWidthUp    = -3
	dockStarColor  = -4
	dockSavePreset = -5
)

type penDockWheel struct {
	open, high bool
	tab        int
	arcs       [2]dockArcInput
	card       image.Rectangle
	pivot      image.Point
	swatches   [96]dockWheelOption
	colorCount int
	// Clear visual controls retain semantic click targets. Angular
	// hit regions above them capture regular tap/drag gestures.
	buttons [2][12]widget.Clickable
}

func (a *App) penDockToggleWheel(high bool) {
	w := &a.penDock.wheel
	if w.open && w.high == high {
		w.open = false
		diagnosticPenDockEvent("pendock.wheel.close", false)
		return
	}
	diagnosticPenDockEvent("pendock.wheel.open", false)
	*w = penDockWheel{open: true, high: high, tab: dockWheelNone}
}

func (a *App) penDockWheelView(gtx C, rail image.Rectangle, right bool) {
	w := &a.penDock.wheel
	if !w.open {
		return
	}
	if (w.high && a.cv.Tool != canvas.Highlighter) || (!w.high && a.cv.Tool != canvas.Pen) {
		w.open = false
		return
	}
	sz := gtx.Constraints.Max
	extent := min(float64(gtx.Dp(178)), float64(sz.Y-gtx.Dp(18))/2, float64(sz.X-gtx.Dp(8)))
	if extent < float64(gtx.Dp(80)) {
		w.open = false
		return
	}
	x := 0
	if right {
		x = sz.X
	}
	y := max(int(extent)+1, min(rail.Min.Y+rail.Dy()/2, sz.Y-int(extent)-1))
	w.pivot = image.Pt(x, y)
	w.card = image.Rect(x, y-int(extent), x+int(extent), y+int(extent))
	if right {
		w.card = w.card.Sub(image.Pt(int(extent), 0))
	}
	for layer := range w.arcs {
		if !w.open || layer == 1 && w.tab == dockWheelNone {
			break
		}
		if layer == 1 && w.tab == dockWheelColor && w.colorCount == 0 {
			w.colorCount = a.dockPalette(w, &w.swatches)
		}
		tab := w.tab
		s := &w.arcs[layer]
		n := 5
		if layer == 1 {
			switch tab {
			case dockWheelNib:
				n = len(ink.StyleNames)
				if w.high {
					n = len(wheelPatterns)
				}
			case dockWheelColor:
				n = w.colorCount
			case dockWheelSize:
				n = len(w.widths())
			case dockWheelPresets:
				n = len(a.cfg.PenFavs)
			}
		}
		scale := extent / 178
		radius, delta := 108*scale, .39
		if layer == 1 {
			radius, delta = 154*scale, .34
		}
		g := dockArcGeometry{pivot: w.pivot, radius: radius, half: 22 * scale, step: delta, right: right}
		pick := func(i int) { a.dockChoose(w, layer, i, &w.swatches, w.colorCount) }
		// A clickable receives key and accessibility semantics. Regular
		// presses hit the angular gesture region, not the widget; its own
		// event path is retained for activated semantic controls.
		for j := range s.n {
			if w.buttons[layer][j].Clicked(gtx) {
				pick(s.hits[j].choice)
				break
			}
		}
		g.input(gtx, s, n, layer == 0, pick)
		if layer == 1 && w.tab == dockWheelColor && w.colorCount == 0 {
			w.colorCount = a.dockPalette(w, &w.swatches)
			n = w.colorCount
		}
		if layer == 1 && w.tab == dockWheelPresets {
			n = len(a.cfg.PenFavs)
		}
		if !w.open || layer == 1 && w.tab != tab {
			break
		}
		s.n = 0
		g.band(gtx, s)
		d := max(gtx.Dp(20), int(39*scale))
		put := func(i int, t float64) {
			at := g.at(g.radius, t)
			p := image.Pt(int(at.X)-d/2, int(at.Y)-d/2)
			r := image.Rectangle{Min: p, Max: p.Add(image.Pt(d, d))}
			if s.n >= len(s.hits) {
				return
			}
			j := s.n
			s.hits[j] = dockArcHit{rect: r, choice: i}
			s.n++
			o := dockWheelOption{}
			if layer == 0 {
				o = a.dockPrimary(w, i)
			} else {
				o = a.dockChoice(w, i, &w.swatches)
			}
			a.dockOptionLayout(gtx, &w.buttons[layer][j], r, o)
			c := clip.Rect(r).Push(gtx.Ops)
			event.Op(gtx.Ops, s)
			c.Pop()
		}
		railWidth := 0
		if rail.Dy() > rail.Dx() {
			railWidth = rail.Dx()
		}
		visible := math.Acos(min(.98, float64(railWidth+d/2)/g.radius))
		if layer == 0 {
			limit := min(.82, visible)
			for i := int(math.Floor(s.offset - 2)); i <= int(math.Ceil(s.offset+2)); i++ {
				t := (float64(i) - s.offset) * delta
				if math.Abs(t) <= limit {
					put((i%n+n)%n, t)
				}
			}
		} else {
			limit := min(1.05, visible)
			switch tab {
			case dockWheelSize, dockWheelColor, dockWheelPresets:
				limit = min(.72, visible-delta)
			}
			limit = max(limit, .1)
			// Keep unscrollable sets centered on initial entry. Finite
			// lists never wrap so the pinned segment always starts at 0.
			shift := s.offset
			if n <= 3 && tab != dockWheelSize && tab != dockWheelColor {
				shift = float64(n-1) / 2
			}
			for i := max(0, int(math.Floor(shift-limit/delta))); i < n; i++ {
				t := (float64(i) - shift) * delta
				if t > limit {
					break
				}
				if t >= -limit {
					put(i, t)
				}
			}
			switch tab {
			case dockWheelSize:
				put(dockWidthDown, -min(visible, 1.08))
				put(dockWidthUp, min(visible, 1.08))
			case dockWheelColor:
				put(dockStarColor, min(visible, 1.05))
			case dockWheelPresets:
				if n < maxFavs {
					put(dockSavePreset, min(visible, 1.05))
				}
			}
		}
	}
}
