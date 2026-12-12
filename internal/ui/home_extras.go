package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// onCard is an accent colour as text on a card: lighter on the dark theme,
// darker on the light one, so it reads on both.
func onCard(c color.NRGBA) color.NRGBA {
	if !lightTheme {
		return lighten(c)
	}
	d := func(v uint8) uint8 { return uint8(int(v) * 62 / 100) }
	return color.NRGBA{d(c.R), d(c.G), d(c.B), c.A}
}

// sectionTitle is a small heading with a coloured mark before it.
func (a *App) sectionTitle(gtx C, s string, c1, c2 color.NRGBA) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			r := image.Rectangle{Max: image.Pt(gtx.Dp(4), gtx.Dp(16))}
			gradient(gtx, r, c1, c2, clip.UniformRRect(r, gtx.Dp(2)).Op(gtx.Ops))
			return D{Size: r.Max}
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 9}.Layout(gtx, func(gtx C) D {
				l := material.Body2(a.th, s)
				l.Font.Weight, l.Color, l.TextSize = font.SemiBold, cText, unit.Sp(14)
				return l.Layout(gtx)
			})
		}),
	)
}

// homeAvatar opens a local picture menu.
func (a *App) homeAvatar(gtx C, sz int) D {
	return a.homeAvatarAt(gtx, sz, false)
}

func (a *App) homeAvatarAt(gtx C, sz int, topRight bool) D {
	h := &a.homeUI
	d := h.avatarBtn.Layout(gtx, func(gtx C) D { return a.avatarPicture(gtx, sz, h.avatarBtn.Hovered()) })
	if h.avatarBtn.Hovered() && !h.avatarMenu {
		a.tipRight(gtx, "Change picture", image.Pt(0, -gtx.Dp(32)))
	}
	if !h.avatarMenu {
		return d
	}
	_, _, has := avatarImage()
	macro := op.Record(gtx.Ops)
	big := image.Rect(-gtx.Dp(4000), -gtx.Dp(4000), gtx.Dp(4000), gtx.Dp(4000))
	area := clip.Rect(big).Push(gtx.Ops)
	h.avatarAway.Layout(gtx, func(gtx C) D { return D{Size: big.Max} })
	area.Pop()
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(280), gtx.Dp(420))}
	list := recordWidget(lg, func(gtx C) D {
		return layout.UniformInset(4).Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(200)
			item := func(c *widget.Clickable, g glyph, label string) layout.FlexChild {
				return layout.Rigid(func(gtx C) D { return a.menuRow(gtx, c, g, label, "") })
			}
			ch := []layout.FlexChild{item(&h.avChange, iconGlyph(icons.ImageCameraAlt), "Change picture…")}
			if has {
				ch = append(ch, item(&h.avRemove, gDelete, "Remove picture"))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
		})
	})
	pos := image.Pt(0, -list.dims.Size.Y-gtx.Dp(8))
	if topRight {
		pos = image.Pt(sz-list.dims.Size.X, sz+gtx.Dp(8))
	}
	t := offset(gtx, pos.X, pos.Y)
	r := image.Rectangle{Max: list.dims.Size}
	paint.FillShape(gtx.Ops, cShadow, clip.UniformRRect(r.Add(image.Pt(0, gtx.Dp(3))), gtx.Dp(10)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cBorder, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(10)).Path(gtx.Ops), Width: 1}.Op())
	list.call.Add(gtx.Ops)
	t.Pop()
	op.Defer(gtx.Ops, macro.Stop())
	return d
}

func plural2(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// panel is a flat Home-style card of width w.
func panel(gtx C, w int, content layout.Widget) D {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(16).Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return content(gtx)
	})
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	rad := gtx.Dp(12)
	paint.FillShape(gtx.Ops, cardBG, clip.UniformRRect(r, rad).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cardLine, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
	call.Add(gtx.Ops)
	return dims
}
