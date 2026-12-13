package ui

import (
	"fmt"
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

const (
	tabletZoomVisualHeight = 28
	tabletZoomTouchSize    = 48
	tabletBottomPillWidth  = 264
)

// Fixed matching outer dimensions are only used for the two visible
// bottom corner pills on a wide reader. Compact panes keep natural sizing.
func (a *App) pairedTabletBottomPills(gtx C) bool {
	return a.tabletReaderCompact(gtx) && a.cfg.KeepButtons && a.studyReaderRoot() == nil && gtx.Constraints.Max.X >= gtx.Dp(560)
}

func matchedTabletBottomPill(gtx C, content op.CallOp, measured D) D {
	width := min(gtx.Constraints.Max.X, max(gtx.Dp(tabletBottomPillWidth), measured.Size.X))
	size := image.Pt(width, max(gtx.Dp(tabletZoomTouchSize), measured.Size.Y))
	surface(gtx, image.Rectangle{Max: size}, size.Y/2)
	defer op.Offset(size.Sub(measured.Size).Div(2)).Push(gtx.Ops).Pop()
	content.Add(gtx.Ops)
	return D{Size: size}
}

// The pill surface and glyphs are deliberately smaller than their interactive
// bounds; shrinking the touch area along with the decoration is hard to use.
func (a *App) tabletZoomPill(gtx C) D {
	gtx.Constraints.Min = image.Point{}
	narrow := gtx.Constraints.Max.X < gtx.Dp(248)
	stack := gtx.Constraints.Max.X < gtx.Dp(196)
	m := op.Record(gtx.Ops)
	var dims D
	pressure := layout.Rigid(func(g C) D { return a.tabletPressureBadge(g, narrow && !stack) })
	value := layout.Rigid(func(g C) D {
		return a.text(g, fmt.Sprintf("%d%%", int(a.cv.Zoom*100+0.5)), cText, 12)
	})
	out := layout.Rigid(func(g C) D { return tabletZoomButton(g, &a.zoomOut, gMinus, "Zoom out") })
	in := layout.Rigid(func(g C) D { return tabletZoomButton(g, &a.zoomIn, gZoomIn, "Zoom in") })
	fit := layout.Rigid(func(g C) D { return tabletZoomButton(g, &a.fit, gFit, "Fit width") })
	if stack {
		dims = layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(g C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(g, pressure, value)
			}),
			layout.Rigid(func(g C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(g, out, in, fit)
			}),
		)
	} else {
		dims = layout.Flex{Alignment: layout.Middle}.Layout(gtx, pressure, out, value, in, fit)
	}
	content := m.Stop()
	if a.pairedTabletBottomPills(gtx) && !stack {
		return matchedTabletBottomPill(gtx, content, dims)
	}
	h := gtx.Dp(tabletZoomVisualHeight)
	y := (dims.Size.Y - h) / 2
	if stack {
		y = 0
		h = dims.Size.Y - gtx.Dp((tabletZoomTouchSize-tabletZoomVisualHeight)/2)
	}
	surface(gtx, image.Rect(0, y, dims.Size.X, y+h), h/2)
	content.Add(gtx.Ops)
	return dims
}

func (a *App) tabletPressureBadge(gtx C, narrow bool) D {
	col, label := cMuted, "Simulated"
	if a.in.PressureSeen {
		col, label = cAccent, ""
	}
	return layout.Inset{Left: 7, Right: 3}.Layout(gtx, func(g C) D {
		rec := op.Record(g.Ops)
		dims := layout.Flex{Alignment: layout.Middle}.Layout(g,
			layout.Rigid(func(g C) D {
				sz := g.Dp(12)
				gPen(g, sz, col)
				return D{Size: image.Pt(sz, sz)}
			}),
			layout.Rigid(func(g C) D {
				if narrow || label == "" {
					return D{}
				}
				return layout.Inset{Left: 4}.Layout(g, func(g C) D {
					return a.text(g, label, col, 11)
				})
			}),
		)
		content := rec.Stop()
		defer clip.Rect{Max: dims.Size}.Push(g.Ops).Pop()
		semantic.DescriptionOp(a.in.Mode()).Add(g.Ops)
		content.Add(g.Ops)
		return dims
	})
}

func tabletZoomButton(gtx C, button *widget.Clickable, icon glyph, label string) D {
	w, h := min(gtx.Dp(tabletZoomTouchSize), gtx.Constraints.Max.X), gtx.Dp(tabletZoomTouchSize)
	gtx.Constraints.Min = image.Point{}
	return button.Layout(gtx, func(g C) D {
		semantic.Button.Add(g.Ops)
		semantic.DescriptionOp(label).Add(g.Ops)
		iconSize := g.Dp(14)
		col := cText
		if button.Hovered() || button.Pressed() {
			col = cAccent
			d := min(w, g.Dp(34))
			r := image.Rect((w-d)/2, (h-d)/2, (w+d)/2, (h+d)/2)
			if !r.Empty() {
				paint.FillShape(g.Ops, cSurface2, clip.UniformRRect(r, g.Dp(9)).Op(g.Ops))
			}
		}
		defer op.Offset(image.Pt((w-iconSize)/2, (h-iconSize)/2)).Push(g.Ops).Pop()
		icon(g, iconSize, col)
		return D{Size: image.Pt(w, h)}
	})
}
