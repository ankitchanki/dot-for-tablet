package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// settingsOver is Settings in a panel over the notebook, which stays open
// behind it. Esc, ✕ or a click outside closes it.
func (a *App) settingsOver(gtx C) {
	s := &a.settingsUI
	if !s.over {
		return
	}
	full := gtx.Constraints.Max
	shift := a.backShift
	s.dimmer.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, uint8(0x70 * (1 - max(shift, -shift)))}, clip.Rect{Max: full}.Op())
		return D{Size: full}
	})
	size := image.Pt(min(full.X-gtx.Dp(24), gtx.Dp(930)), min(full.Y-gtx.Dp(136), gtx.Dp(680)))
	if size.Y < gtx.Dp(300) { // a short window: all of it
		size.Y = full.Y - gtx.Dp(24)
	}
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	defer offset(gtx, (full.X-size.X)/2+int(float32(full.X)*shift*0.7), (full.Y-size.Y)/2).Pop()
	r, rad := image.Rectangle{Max: size}, gtx.Dp(14)
	surface(gtx, r, rad)
	defer clip.UniformRRect(r.Inset(1), rad).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, homeBG)
	gtx.Constraints = layout.Exact(size)
	a.settingsView(gtx)
}
