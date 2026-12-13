package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type settingsSection struct {
	title  string
	icon   glyph
	groups []group
}

func settingsSectionForRow(sections []settingsSection, row string, fallback int) int {
	for i, section := range sections {
		for _, g := range section.groups {
			for _, r := range g.rows {
				if r.name == row {
					return i
				}
			}
		}
	}
	return fallback
}

func (a *App) splitSettings(gtx C, sections []settingsSection, body layout.Widget) D {
	s := &a.settingsUI
	title := func(gtx C) D {
		return layout.Inset{Left: 20, Right: 16}.Layout(gtx, func(gtx C) D {
			if a.home {
				return a.pageTitle(gtx, "Settings", "", nil)
			}
			return a.pageTitle(gtx, "Settings", "", func(gtx C) D {
				return a.iconBtnFeedback(gtx, &s.close, gClose, false, "Close settings", false)
			})
		})
	}
	rail := func(gtx C) D {
		w := min(gtx.Dp(176), gtx.Constraints.Max.X/4)
		h := gtx.Constraints.Max.Y
		defer clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops).Pop()
		paint.FillShape(gtx.Ops, cardLine, clip.Rect(image.Rect(w-1, 0, w, h)).Op())
		gtx.Constraints = layout.Exact(image.Pt(w, h))
		s.sectionList.Axis = layout.Vertical
		s.sectionList.SetDirectDrag(true)
		return a.scroll(&s.sectionList).Layout(gtx, len(sections), func(gtx C, i int) D {
			section := sections[i]
			return layout.Inset{Left: 10, Right: 8, Bottom: 4}.Layout(gtx, func(gtx C) D {
				tag := settingsHoverTag{category: true, row: settingsRowID{name: section.title}}
				if s.hover.over(gtx, tag) && i != s.section {
					paintSettingsHover(gtx, image.Pt(gtx.Constraints.Max.X, gtx.Dp(32)))
				}
				d := a.sideRow(gtx, &s.sections[i], section.icon, section.title, false, sideLook{on: i == s.section})
				settingsHoverArea(gtx, tag, d.Size)
				return d
			})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(title), layout.Flexed(1, func(gtx C) D {
		return layout.Flex{}.Layout(gtx, layout.Rigid(rail), layout.Flexed(1, func(gtx C) D {
			return a.pageList(gtx, &s.list, []layout.Widget{body})
		}))
	}))
}
