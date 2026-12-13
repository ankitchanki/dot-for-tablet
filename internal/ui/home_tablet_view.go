package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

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
	if tabletHomePenPreview {
		return a.tabletHomeBodyBar(gtx, title, gallery)
	}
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
	h := &a.homeUI
	h.continuePath = ""
	n := a.continueReadingNote()
	if n == nil {
		return D{}
	}
	h.continuePath = n.path
	summary := ""
	if s := a.tabletSession; s != nil && s.enabled {
		summary = s.previous.label(time.Local)
	}
	return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx C) D {
		return h.continueBtn.Layout(gtx, func(gtx C) D {
			semantic.DescriptionOp("Continue reading: " + n.name).Add(gtx.Ops)
			gtx.Constraints.Min = image.Point{}
			body := recordWidget(gtx, func(gtx C) D {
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
									}),
									layout.Rigid(func(gtx C) D {
										if summary == "" {
											return D{}
										}
										label := material.Body2(a.th, summary)
										label.TextSize, label.MaxLines, label.Color = unit.Sp(11), 3, cMuted
										return layout.Inset{Top: 3}.Layout(gtx, label.Layout)
									}))
							})
						}),
						layout.Rigid(func(gtx C) D { return a.text(gtx, a.continueReadingPosition(n), cMuted, 12) }))
				})
			})
			size := image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(55), body.dims.Size.Y))
			fill := cardBG
			if h.continueBtn.Pressed() {
				fill = cardHover
			}
			paint.FillShape(gtx.Ops, fill, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Op(gtx.Ops))
			body.call.Add(gtx.Ops)
			return D{Size: size}
		})
	})
}

func (a *App) tabletHomeBodyBar(gtx C, title layout.Widget, gallery bool) D {
	h := &a.homeUI
	w := gtx.Constraints.Max.X
	wide := w >= gtx.Dp(570)
	var searchSz image.Point
	right := func(g C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(g,
			layout.Flexed(1, func(g C) D { d := a.searchBox(g); searchSz = d.Size; return d }),
			layout.Rigid(func(g C) D {
				if gallery {
					return D{}
				}
				if w < gtx.Dp(390) {
					return a.iconBtn(g, &h.contentSearch.start, gSearch, false, "Search inside files")
				}
				return a.flatButton(g, &h.contentSearch.start, gSearch, "In files", false)
			}))
	}
	withSort := func(height int) D {
		if gallery {
			return D{Size: image.Pt(w, height)}
		}
		t := offset(gtx, 0, height+gtx.Dp(5))
		d := a.tabletLibrarySortBar(gtx)
		t.Pop()
		y := height + gtx.Dp(5) + d.Size.Y + gtx.Dp(4)
		t = offset(gtx, 0, y)
		k := a.tabletLibraryKindBar(gtx)
		t.Pop()
		return D{Size: image.Pt(w, y+k.Size.Y)}
	}
	if wide {
		left := gtx
		left.Constraints.Max.X = w / 2
		l := recordWidget(left, title)
		g := gtx
		x := w / 2
		g.Constraints = layout.Exact(image.Pt(w-x, gtx.Dp(39)))
		r := offset(gtx, x, 0)
		rd := right(g)
		r.Pop()
		p := offset(gtx, 0, max(0, (rd.Size.Y-l.dims.Size.Y)/2))
		l.call.Add(gtx.Ops)
		p.Pop()
		h.geo["search"] = image.Rectangle{Min: image.Pt(x, 0), Max: image.Pt(x+searchSz.X, searchSz.Y)}
		return withSort(max(l.dims.Size.Y, rd.Size.Y))
	}
	d := title(gtx)
	y := d.Size.Y + gtx.Dp(5)
	p := offset(gtx, 0, y)
	r := right(gtx)
	p.Pop()
	h.geo["search"] = image.Rectangle{Min: image.Pt(0, y), Max: image.Pt(searchSz.X, y+searchSz.Y)}
	return withSort(y + r.Size.Y)
}
