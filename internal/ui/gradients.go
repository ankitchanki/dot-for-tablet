package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

var (
	hueViolet = color.NRGBA{0x8b, 0x5c, 0xff, 0xff}
	hueBlue   = color.NRGBA{0x2f, 0x9b, 0xff, 0xff}
	hueTeal   = color.NRGBA{0x14, 0xc8, 0xb4, 0xff}
	hueGreen  = color.NRGBA{0x3d, 0xd6, 0x6b, 0xff}
	hueYellow = color.NRGBA{0xff, 0xc4, 0x2e, 0xff}
	hueOrange = color.NRGBA{0xff, 0x86, 0x3d, 0xff}
	hueRed    = color.NRGBA{0xff, 0x4f, 0x6a, 0xff}
	huePink   = color.NRGBA{0xff, 0x5c, 0xc0, 0xff}
)

// gradient paints shape with a diagonal gradient across r.
func gradient(gtx C, r image.Rectangle, c1, c2 color.NRGBA, shape clip.Op) {
	defer shape.Push(gtx.Ops).Pop()
	paint.LinearGradientOp{
		Stop1: f32.Pt(float32(r.Min.X), float32(r.Min.Y)), Color1: c1,
		Stop2: f32.Pt(float32(r.Max.X), float32(r.Max.Y)), Color2: c2,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

func (a *App) gradientButton(gtx C, c *widget.Clickable, g glyph, label string, c1, c2 color.NRGBA) D {
	return c.Layout(gtx, func(gtx C) D {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 14}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(16)
					g(gtx, sz, cWhite)
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D {
						l := material.Body2(a.th, label)
						l.Color, l.TextSize, l.Font.Weight = cWhite, unit.Sp(13.5), font.SemiBold
						return l.Layout(gtx)
					})
				}),
			)
		})
		call := m.Stop()
		r := image.Rectangle{Max: dims.Size}
		rad := gtx.Dp(8)
		hover, press, _ := a.motion(gtx, c, false)
		defer pressed(gtx, dims.Size, press).Pop()
		c1, c2 := blend(c1, lighten(c1), hover), blend(c2, lighten(c2), hover)
		glow := r.Inset(-gtx.Dp(3))
		paint.FillShape(gtx.Ops, withAlpha(c2, 0x38), clip.UniformRRect(glow, rad+gtx.Dp(3)).Op(gtx.Ops))
		gradient(gtx, r, c1, c2, clip.UniformRRect(r, rad).Op(gtx.Ops))
		call.Add(gtx.Ops)
		return dims
	})
}

func lighten(c color.NRGBA) color.NRGBA {
	l := func(v uint8) uint8 { return uint8(min(255, int(v)+28)) }
	return color.NRGBA{l(c.R), l(c.G), l(c.B), c.A}
}

func ease(t float64) float64 { // ease-out cubic, 0..1
	t = max(0, min(1, t))
	return 1 - math.Pow(1-t, 3)
}
