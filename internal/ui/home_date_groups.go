package ui

import (
	"image"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type libraryDateGroups struct {
	mode, filter       string
	month, date, clear widget.Clickable
	groups             map[string]*widget.Clickable
}

func libraryDateMode(mode string) string {
	if mode == "month" || mode == "date" {
		return mode
	}
	return ""
}

func (a *App) libraryDateFilterClicks(gtx C) bool {
	if !tabletHomePenPreview || a.homePage() != "notebooks" {
		return false
	}
	h := &a.homeUI
	s := &h.dateGroups
	for _, v := range []struct {
		mode string
		c    *widget.Clickable
	}{{"month", &s.month}, {"date", &s.date}} {
		if v.c.Clicked(gtx) {
			if s.mode != v.mode {
				s.mode, s.filter, s.groups = v.mode, "", nil
				h.list.Position = layout.Position{}
			}
			h.byName, a.cfg.SortByName = false, false
			a.saveLibraryDateOrder(v.mode)
			return true
		}
	}
	if s.clear.Clicked(gtx) {
		s.filter = ""
		h.list.Position = layout.Position{}
		return true
	}
	if s.mode == "" {
		return false
	}
	for key, c := range s.groups {
		if c.Clicked(gtx) {
			if s.filter == key {
				s.filter = ""
			} else {
				s.filter = key
			}
			h.list.Position = layout.Position{}
			return true
		}
	}
	return false
}

func (a *App) filteredLibraryDates(notes []*noteInfo, pinned int, loc *time.Location) ([]*noteInfo, int) {
	m := &a.homeUI.dateGroups
	if !tabletHomePenPreview || m.mode == "" || m.filter == "" {
		return notes, pinned
	}
	var matching []*noteInfo
	pins := 0
	for i, n := range notes {
		key, _ := modifiedLibraryGroup(n.mod, loc, m.mode)
		if key == m.filter {
			matching = append(matching, n)
			if i < pinned {
				pins++
			}
		}
	}
	return matching, pins
}

func modifiedLibraryGroup(t time.Time, loc *time.Location, mode string) (key, label string) {
	if t.IsZero() {
		return "unknown", "Unknown modified date"
	}
	if loc != nil {
		t = t.In(loc)
	}
	if mode == "month" {
		return t.Format("2006-01"), t.Format("January 2006")
	}
	return t.Format("2006-01-02"), t.Format("2 January 2006")
}

func (a *App) libraryDateGroupTitle(gtx C, id, label string) D {
	s := &a.homeUI.dateGroups
	if id == "" || !tabletHomePenPreview || s.mode == "" {
		return a.groupTitle(gtx, label)
	}
	if s.groups == nil {
		s.groups = map[string]*widget.Clickable{}
	}
	c := s.groups[id]
	if c == nil {
		c = new(widget.Clickable)
		s.groups[id] = c
	}
	return c.Layout(gtx, func(g C) D {
		semantic.Button.Add(g.Ops)
		semantic.DescriptionOp("Filter last modified: " + label).Add(g.Ops)
		semantic.SelectedOp(s.filter == id).Add(g.Ops)
		return a.groupTitle(g, label)
	})
}

func (a *App) tabletLibrarySortBar(gtx C) D {
	h := &a.homeUI
	dt := &h.dateGroups
	w := min(gtx.Constraints.Max.X, gtx.Dp(390))
	if w <= 0 {
		return D{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(g C) D {
			g.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, g.Constraints.Max.Y)}
			switches := []struct {
				c          *widget.Clickable
				title, acc string
				selected   bool
			}{
				{&h.sortRecent, "Recent", "Recently modified", !h.byName && dt.mode == ""},
				{&h.sortName, "A–Z", "Name A to Z", h.byName},
				{&dt.month, "Month", "Group by month last modified", dt.mode == "month"},
				{&dt.date, "Date", "Group by date last modified", dt.mode == "date"},
			}
			cols := make([]layout.FlexChild, 0, len(switches))
			for _, b := range switches {
				cols = append(cols, layout.Flexed(1, func(c C) D {
					return b.c.Layout(c, func(c C) D {
						semantic.Button.Add(c.Ops)
						semantic.DescriptionOp(b.acc).Add(c.Ops)
						semantic.SelectedOp(b.selected).Add(c.Ops)
						r := image.Rect(0, 0, c.Constraints.Max.X, c.Dp(34))
						fill, tint := buttonBG, cMuted
						if b.selected {
							fill, tint = markBG, cText
						} else if b.c.Hovered() || b.c.Pressed() {
							fill = cardHover
						}
						paint.FillShape(c.Ops, fill, clip.UniformRRect(r.Inset(c.Dp(1)), c.Dp(7)).Op(c.Ops))
						c.Constraints = layout.Exact(r.Max)
						return layout.Center.Layout(c, func(c C) D {
							l := material.Body2(a.th, b.title)
							l.Color, l.TextSize, l.MaxLines = tint, unit.Sp(12.5), 1
							return l.Layout(c)
						})
					})
				}))
			}
			return layout.Flex{}.Layout(g, cols...)
		}),
		layout.Rigid(func(g C) D {
			if dt.mode == "" {
				return D{}
			}
			if dt.filter == "" {
				return a.text(g, "Last modified · Tap a heading to filter", cMuted, 11)
			}
			label := dt.filter
			pattern := "2006-01-02"
			if dt.mode == "month" {
				pattern = "2006-01"
			}
			if t, err := time.Parse(pattern, label); err == nil {
				_, label = modifiedLibraryGroup(t, time.UTC, dt.mode)
			}
			if label == "unknown" {
				label = "Unknown modified date"
			}
			return a.flatButton(g, &dt.clear, gClose, "Clear: "+label, false)
		}))
}
