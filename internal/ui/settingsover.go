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
	if touchUI && size.X > 2*rad && size.Y > 2*rad {
		// Only the shadow below the opaque panel can show through.
		shadow := image.Rect(0, size.Y-rad, size.X, size.Y).Add(image.Pt(0, gtx.Dp(3)))
		paint.FillShape(gtx.Ops, cShadow, clip.RRect{Rect: shadow, SW: rad, SE: rad}.Op(gtx.Ops))
		settingsCard(gtx, r, rad, homeBG, cBorder)
		block(gtx, r, rad)
		size.Y -= rad / 2 // keep the scrollbar inside the rounded bottom corner
		// Don't intersect every list item and glyph with a screen-sized
		// rounded mask. Controls already have a gutter inside the edge.
		defer clip.Rect(r.Inset(1)).Push(gtx.Ops).Pop()
	} else {
		surface(gtx, r, rad)
		defer clip.UniformRRect(r.Inset(1), rad).Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, homeBG)
	}
	gtx.Constraints = layout.Exact(size)
	a.settingsView(gtx)
}

// Only the caps need curved paths. The large opaque middle is a simple
// rectangle, not two full-card stencil masks for a fill and a stroke.
func settingsCard(gtx C, r image.Rectangle, rad int, bg, line color.NRGBA) {
	if r.Empty() {
		return
	}
	rad = min(rad, r.Dx()/2, r.Dy()/2)
	if rad < 2 {
		paint.FillShape(gtx.Ops, bg, clip.Rect(r).Op())
		return
	}
	x0, y0, x1, y1 := r.Min.X, r.Min.Y, r.Max.X, r.Max.Y
	top, bottom := image.Rect(x0, y0, x1, y0+rad), image.Rect(x0, y1-rad, x1, y1)
	paint.FillShape(gtx.Ops, line, clip.RRect{Rect: top, NW: rad, NE: rad}.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, line, clip.RRect{Rect: bottom, SW: rad, SE: rad}.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(x0, y0+rad, x0+1, y1-rad)).Op())
	paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(x1-1, y0+rad, x1, y1-rad)).Op())
	top.Min, top.Max.X = image.Pt(x0+1, y0+1), x1-1
	bottom.Min.X, bottom.Max = x0+1, image.Pt(x1-1, y1-1)
	paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: top, NW: rad - 1, NE: rad - 1}.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: bottom, SW: rad - 1, SE: rad - 1}.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, bg, clip.Rect(image.Rect(x0+1, y0+rad, x1-1, y1-rad)).Op())
}
