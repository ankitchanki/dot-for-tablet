//go:build android || tabletpreview

package ui

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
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
	dockWheelPattern
)

const (
	dockWidthDown   = -2
	dockWidthUp     = -3
	dockStarColor   = -4
	dockSavePreset  = -5
	dockCustomColor = -6
)

type penDockWheel struct {
	open, high                               bool
	tab                                      int
	arcs                                     [3]dockArcInput
	picked                                   bool
	picker                                   *colorPicker
	pickerCancel, pickerApply, pickerOutside widget.Clickable
	card                                     image.Rectangle
	pivot                                    image.Point
	swatches                                 [96]dockWheelOption
	colorCount                               int
	// Clear visual controls retain semantic click targets. Angular
	// hit regions above them capture regular tap/drag gestures.
	buttons [3][12]widget.Clickable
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
	if !high {
		w.arcs[0].offset = float64(a.cv.PenStyle)
	}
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
	extentDP := float64(220)
	if w.high {
		extentDP = 178
	}
	extent := min(float64(gtx.Dp(unit.Dp(extentDP))), float64(sz.Y-gtx.Dp(18))/2, float64(sz.X-gtx.Dp(8)))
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
	outer := w.detailsLayer()
	for layer := range w.arcs {
		s := &w.arcs[layer]
		if !w.open || w.high && layer > outer || !w.high && layer == 1 && !w.picked ||
			layer == outer && w.tab == dockWheelNone {
			s.n = 0
			continue
		}
		if layer == outer && w.tab == dockWheelColor && w.colorCount == 0 {
			w.colorCount = a.dockPalette(w, &w.swatches)
		}
		tab := w.tab
		n, circular := 5, layer == 0
		if !w.high {
			switch layer {
			case 0:
				n = len(ink.StyleNames)
			case 1:
				n = len(penDockSettings)
			}
		}
		if layer == outer {
			switch tab {
			case dockWheelNib:
				n = len(wheelPatterns)
			case dockWheelPattern:
				n = len(wheelPenPatterns)
			case dockWheelColor:
				n = w.colorCount
			case dockWheelSize:
				n = len(w.widths())
			case dockWheelPresets:
				n = len(a.cfg.PenFavs)
			}
		}
		scale := extent / extentDP
		radius, delta, half := 108*scale, .39, 22*scale
		if w.high && layer == 1 {
			radius, delta = 154*scale, .34
		} else if !w.high {
			radius = [...]float64{96, 147, 196}[layer] * scale
			half = 24.5 * scale
			delta = [...]float64{.45, .40, .34}[layer]
		}
		g := dockArcGeometry{pivot: w.pivot, radius: radius, half: half, step: delta, right: right}
		pick := func(i int) { a.dockChoose(w, layer, i, &w.swatches, w.colorCount) }
		// A clickable receives key and accessibility semantics. Regular
		// presses hit the angular gesture region, not the widget; its own
		// event path is retained for activated semantic controls.
		if w.picker == nil {
			for j := range s.n {
				if w.buttons[layer][j].Clicked(gtx) {
					pick(s.hits[j].choice)
					break
				}
			}
			g.input(gtx, s, n, circular, pick)
		}
		if layer == outer && w.tab == dockWheelColor && w.colorCount == 0 {
			w.colorCount = a.dockPalette(w, &w.swatches)
			n = w.colorCount
		}
		if layer == outer && w.tab == dockWheelPresets {
			n = len(a.cfg.PenFavs)
		}
		if !w.open || layer == outer && w.tab != tab {
			s.n = 0
			gtx.Execute(op.InvalidateCmd{})
			continue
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
				if w.high {
					o = a.dockPrimary(w, i)
				} else {
					o = a.dockPenType(w, i)
				}
			} else if layer < outer {
				o = a.dockPenSetting(w, i)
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
			limit := min(1.02, visible)
			if w.high {
				limit = min(.82, visible)
			}
			for i := int(math.Floor(s.offset - limit/delta)); i <= int(math.Ceil(s.offset+limit/delta)); i++ {
				t := (float64(i) - s.offset) * delta
				if math.Abs(t) <= limit {
					put((i%n+n)%n, t)
				}
			}
		} else if layer < outer {
			// Four fixed modules. Fit them between the rail and the apex
			// even when only a short split-screen pane is available.
			step := min(delta, visible/1.5)
			for i := range penDockSettings {
				put(i, (float64(i)-1.5)*step)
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
				if !w.high {
					put(dockCustomColor, -min(visible, 1.05))
				}
			case dockWheelPresets:
				if n < maxFavs {
					put(dockSavePreset, min(visible, 1.05))
				}
			}
		}
	}
}

var penDockSettings = [...]int{dockWheelSize, dockWheelPattern, dockWheelColor, dockWheelPresets}

func (w *penDockWheel) detailsLayer() int {
	if w.high {
		return 1
	}
	return 2
}

// Back dismisses the innermost interaction before closing the whole dock.
func (w *penDockWheel) back() {
	switch {
	case w.picker != nil:
		w.picker = nil
	case w.tab != dockWheelNone:
		w.tab = dockWheelNone
		w.arcs[w.detailsLayer()] = dockArcInput{}
	case w.picked:
		w.picked = false
		w.arcs[1] = dockArcInput{}
	default:
		w.open = false
	}
}
