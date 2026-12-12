package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/marks"
)

func (a *App) tabletHomeBar(gtx C, title layout.Widget, gallery bool) D {
	h := &a.homeUI
	w := gtx.Constraints.Max.X
	theme, themeName := gSun, "Light theme"
	if lightTheme {
		theme, themeName = gMoon, "Dark theme"
	}
	action := func(c *widget.Clickable, g glyph, desc string, on bool) layout.Widget {
		return func(gtx C) D {
			semantic.DescriptionOp(desc).Add(gtx.Ops)
			return a.iconBtn(gtx, c, g, on, desc)
		}
	}
	profile := func(gtx C) D {
		semantic.DescriptionOp("Profile picture").Add(gtx.Ops)
		return a.homeAvatarAt(gtx, gtx.Dp(36), true)
	}
	importSz := image.Point{}
	importAction := func(gtx C) D {
		var d D
		if w >= gtx.Dp(620) {
			d = a.flatButton(gtx, &h.openBtn, gFolder, "Import", false)
		} else {
			d = action(&h.openBtn, gFolder, "Open or import", false)(gtx)
		}
		importSz = d.Size
		return d
	}
	actions := recordWidget(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(importAction),
			layout.Rigid(layout.Spacer{Width: 6}.Layout),
			layout.Rigid(action(&h.themeBtn, theme, themeName, false)),
			layout.Rigid(action(&h.navSettings, gSettings, "Settings", a.settingsUI.on)),
			layout.Rigid(profile))
	})
	ax := max(0, w-actions.dims.Size.X)
	if ax > 0 {
		t := offset(gtx, ax, 0)
		actions.call.Add(gtx.Ops)
		t.Pop()
		sz := gtx.Dp(36)
		sx := ax + importSz.X + gtx.Dp(6) + sz
		h.geo["settings-shortcut"] = image.Rect(sx, 0, sx+sz, sz)
		iy := (actions.dims.Size.Y - importSz.Y) / 2
		h.geo["open"] = image.Rect(ax, iy, ax+importSz.X, iy+importSz.Y)
		h.geo["pdf"] = h.geo["open"]
	}
	left := gtx
	left.Constraints.Max.X = max(0, ax-gtx.Dp(12))
	left.Constraints.Min = image.Point{}
	titleY := 0
	if left.Constraints.Max.X < gtx.Dp(140) {
		left.Constraints.Max.X = w
		titleY = actions.dims.Size.Y + gtx.Dp(6)
	}
	t := offset(gtx, 0, titleY)
	titleH := layout.Inset{Top: 4}.Layout(left, title).Size.Y
	t.Pop()
	y := max(titleY+titleH, actions.dims.Size.Y) + gtx.Dp(6)
	t = offset(gtx, 0, y)
	row := layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, func(gtx C) D {
		d := a.searchBox(gtx)
		h.geo["search"] = image.Rectangle{Max: d.Size}.Add(image.Pt(0, y))
		return d
	}), layout.Rigid(func(gtx C) D {
		if gallery || w < gtx.Dp(210) {
			return D{}
		}
		return segmented(gtx, a, []segment{{&h.sortRecent, "Recent", !h.byName}, {&h.sortName, "A–Z", h.byName}})
	}))
	t.Pop()
	return D{Size: image.Pt(w, y+row.Size.Y)}
}

func (a *App) continueReadingNote() *noteInfo {
	for _, path := range a.cfg.Recent {
		for _, n := range a.homeUI.all {
			if n.path == path {
				return n
			}
		}
	}
	return nil
}

func (a *App) continueReadingPosition(n *noteInfo) string {
	if p := marks.Of(n.path).View.Page; p > 0 {
		return fmt.Sprintf("Page %d", p)
	}
	if n.pdf || strings.EqualFold(filepath.Ext(n.path), ".pdf") {
		return "Page 1"
	}
	if n.pages > 0 {
		return fmt.Sprintf("%d %s", n.pages, plural2(n.pages, "page", "pages"))
	}
	return strings.ToUpper(strings.TrimPrefix(filepath.Ext(n.path), "."))
}

func (a *App) homeContinue(gtx C) D {
	n := a.continueReadingNote()
	if n == nil {
		return D{}
	}
	h := &a.homeUI
	h.continuePath = n.path
	return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx C) D {
		return h.continueBtn.Layout(gtx, func(gtx C) D {
			semantic.DescriptionOp("Continue reading: " + n.name).Add(gtx.Ops)
			bounds := image.Rectangle{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(55))}
			fill := cardBG
			if h.continueBtn.Pressed() {
				fill = cardHover
			}
			paint.FillShape(gtx.Ops, fill, clip.UniformRRect(bounds, gtx.Dp(8)).Op(gtx.Ops))
			gtx.Constraints.Min = image.Point{}
			return layout.Inset{Top: 7, Bottom: 7, Left: 12, Right: 12}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						sz := gtx.Dp(20)
						g := gSetup
						if n.pdf || strings.EqualFold(filepath.Ext(n.path), ".pdf") {
							g = gPDF
						}
						g(gtx, sz, cAccent)
						return D{Size: image.Pt(sz, sz)}
					}),
					layout.Flexed(1, func(gtx C) D {
						return layout.Inset{Left: 10, Right: 8}.Layout(gtx, func(gtx C) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return a.text(gtx, "Continue reading", cMuted, 11) }),
								layout.Rigid(func(gtx C) D {
									l := material.Body2(a.th, n.name)
									l.TextSize, l.Font.Weight, l.MaxLines, l.Color = unit.Sp(14), font.SemiBold, 1, cText
									return l.Layout(gtx)
								}))
						})
					}),
					layout.Rigid(func(gtx C) D { return a.text(gtx, a.continueReadingPosition(n), cMuted, 12) }))
			})
		})
	})
}
