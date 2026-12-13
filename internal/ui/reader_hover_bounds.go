//go:build android || tabletpreview

package ui

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func (a *App) drawTabletControlTooltip(gtx C, bar image.Rectangle, label string) image.Rectangle {
	bounds := (image.Rectangle{Max: gtx.Constraints.Max}).Inset(gtx.Dp(4))
	if label == "" || bounds.Empty() || bar.Empty() {
		return image.Rectangle{}
	}
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(min(gtx.Dp(216), bounds.Dx()), bounds.Dy())}
	text := material.Body2(a.th, label)
	text.Color, text.TextSize = darkPalette.text, unit.Sp(11)
	t := recordWidget(g, func(g C) D {
		return layout.Inset{Top: 3, Bottom: 3, Left: 6, Right: 6}.Layout(g, text.Layout)
	})
	d := op.Record(gtx.Ops)
	at := tabletControlTooltipPosition(bar, t.dims.Size, bounds, gtx.Dp(6))
	p := op.Offset(at).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 12, G: 12, B: 16, A: 240},
		clip.UniformRRect(image.Rectangle{Max: t.dims.Size}, gtx.Dp(6)).Op(gtx.Ops))
	t.call.Add(gtx.Ops)
	p.Pop()
	op.Defer(gtx.Ops, d.Stop())
	return image.Rectangle{Min: at, Max: at.Add(t.dims.Size)}
}

// Pen-hover labels follow the actual pointer source; finger touches and mouse
// motion keep the header icon-only. The layer never takes clicks from a tool.
type readerPenTip struct {
	bounds image.Rectangle
	label  string
	hover  bool
}

func (p *readerPenTip) observe(g C, size image.Point) {
	for {
		e, ok := g.Event(pointer.Filter{Target: p, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Press | pointer.Cancel})
		if !ok {
			break
		}
		m := e.(pointer.Event)
		p.hover = (m.Kind == pointer.Enter || m.Kind == pointer.Move) && m.PenHover && m.Buttons == 0
	}
	pas := pointer.PassOp{}.Push(g.Ops)
	cl := clip.Rect{Max: size}.Push(g.Ops)
	event.Op(g.Ops, p)
	cl.Pop()
	pas.Pop()
}
