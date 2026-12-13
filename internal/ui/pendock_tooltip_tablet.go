//go:build android || tabletpreview

package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// PenDock uses buttons flush to the pane edges, so place each hover label on
// the canvas side. In a short pane a horizontal rail can sit near the bottom;
// prefer above it if there is no room underneath.
func penDockTooltipPosition(button image.Rectangle, dims image.Point, bounds image.Rectangle, gap int, axis layout.Axis, right bool) image.Point {
	mid := button.Min.Add(button.Size().Div(2))
	at := image.Pt(button.Max.X+gap, mid.Y-dims.Y/2)
	if axis == layout.Horizontal {
		at = image.Pt(mid.X-dims.X/2, button.Max.Y+gap)
		if at.Y+dims.Y > bounds.Max.Y {
			at.Y = button.Min.Y - gap - dims.Y
		}
	} else if right {
		at.X = button.Min.X - gap - dims.X
	}
	at.X = max(bounds.Min.X, min(at.X, bounds.Max.X-dims.X))
	at.Y = max(bounds.Min.Y, min(at.Y, bounds.Max.Y-dims.Y))
	return at
}

func (a *App) drawPenDockTooltip(gtx C, buttonAt image.Point, cell int, axis layout.Axis, right bool, label string) {
	edge, gap := gtx.Dp(4), gtx.Dp(8)
	bounds := image.Rectangle{Max: gtx.Constraints.Max}.Inset(edge)
	if bounds.Empty() {
		return
	}
	button := image.Rectangle{Min: buttonAt, Max: buttonAt.Add(image.Pt(cell, cell))}
	// Limit text to the space beside the rail, not just the total pane width.
	width := bounds.Dx()
	if axis != layout.Horizontal {
		if right {
			width = button.Min.X - gap - bounds.Min.X
		} else {
			width = bounds.Max.X - gap - button.Max.X
		}
	}
	if width < gtx.Dp(40) {
		return
	}

	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(min(width, gtx.Dp(152)), bounds.Dy())}
	msg := material.Body2(a.th, label)
	msg.Color, msg.TextSize, msg.MaxLines = darkPalette.text, unit.Sp(11), 1
	txt := recordWidget(g, func(gtx C) D {
		return layout.Inset{Top: 4, Bottom: 4, Left: 7, Right: 7}.Layout(gtx, msg.Layout)
	})
	at := penDockTooltipPosition(button, txt.dims.Size, bounds, gap, axis, right)

	// A tooltip is paint-only. It doesn't grab hover, swallow S Pen taps,
	// reserve layout area, or become an extra accessibility focus stop.
	draw := op.Record(gtx.Ops)
	t := op.Offset(at).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 12, G: 12, B: 16, A: 240},
		clip.UniformRRect(image.Rectangle{Max: txt.dims.Size}, gtx.Dp(6)).Op(gtx.Ops))
	// Confine the informational label to its own bounds and keep it
	// separate from the actionable semantics produced by the icon.
	labelBox := clip.Rect(image.Rectangle{Max: txt.dims.Size}).Push(gtx.Ops)
	txt.call.Add(gtx.Ops)
	labelBox.Pop()
	t.Pop()
	op.Defer(gtx.Ops, draw.Stop())
}
