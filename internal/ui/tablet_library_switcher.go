package ui

import (
	"image"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const (
	libraryHoverGrace    = 360 * time.Millisecond
	libraryTabHoverDelay = 130 * time.Millisecond
)

type librarySwitcher struct {
	trigger, zone, away, allTab       bool // router tags
	triggerHover, zoneHover, heldOpen bool
	opened, right, seen               bool
	touching, skipClick               bool
	pointerID                         pointer.ID
	downAt                            f32.Point
	down, leave, allHoverAt           time.Time
	recent, all, close                widget.Clickable
	allFiles                          bool
	list                              widget.List
	rows                              map[string]*widget.Clickable
	rect                              image.Rectangle
}

func (s *librarySwitcher) dismiss() {
	s.opened, s.heldOpen, s.triggerHover, s.zoneHover = false, false, false, false
	s.leave, s.allHoverAt = time.Time{}, time.Time{}
	s.rect = image.Rectangle{}
}

func (s *librarySwitcher) deferLeave(gtx C) {
	if !s.heldOpen {
		s.leave = gtx.Now.Add(libraryHoverGrace)
		gtx.Execute(op.InvalidateCmd{At: s.leave})
	}
}

func (a *App) tabletLibraryBack(gtx C, button *widget.Clickable, icon glyph, right, study bool, tapped func()) D {
	s := &a.librarySwitch
	s.seen, s.right = true, right
	for {
		v, ok := gtx.Event(pointer.Filter{Target: &s.trigger, Kinds: pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Drag | pointer.Cancel})
		if !ok {
			break
		}
		e := v.(pointer.Event)
		switch e.Kind {
		case pointer.Enter:
			if e.Source == pointer.Mouse {
				s.opened, s.triggerHover, s.leave = true, true, time.Time{}
			}
		case pointer.Leave:
			if e.Source == pointer.Mouse {
				s.triggerHover = false
				s.deferLeave(gtx)
			}
		case pointer.Press:
			if e.Source == pointer.Touch && !s.touching {
				s.touching, s.skipClick = true, false
				s.pointerID, s.downAt, s.down = e.PointerID, e.Position, gtx.Now
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(holdFor)})
			} else if e.Source == pointer.Mouse {
				s.skipClick = false
			}
		case pointer.Drag:
			if s.touching && e.PointerID == s.pointerID {
				d := e.Position.Sub(s.downAt)
				r := float32(gtx.Dp(9))
				if d.X*d.X+d.Y*d.Y > r*r {
					s.touching, s.skipClick = false, true
				}
			}
		case pointer.Release:
			if s.pointerID == e.PointerID {
				s.touching = false
			}
		case pointer.Cancel:
			s.touching = false
			s.triggerHover = false
			s.deferLeave(gtx)
		}
	}
	if s.touching && !s.skipClick && gtx.Now.Sub(s.down) >= holdFor {
		s.opened, s.heldOpen, s.skipClick = true, true, true
	}
	if button.Clicked(gtx) {
		if !s.skipClick {
			s.dismiss()
			tapped()
		}
		s.skipClick = false
	}
	var d D
	if study {
		d = studyRowIcon(gtx, button, icon, "Back to notebooks", false)
	} else {
		// This hover already opens the named Library panel. A second,
		// deferred tooltip would escape local button bounds and draw above
		// the panel (or beyond the window at the left edge).
		d = a.iconBtnFeedbackWithTip(gtx, button, icon, false, "Back to notebooks", false, false)
	}
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &s.trigger)
	return d
}

func (a *App) tabletLibrarySwitcher(gtx C, studyHead int) {
	s := &a.librarySwitch
	defer func() { s.seen = false }()
	if !touchUI || !s.seen || a.home || a.focus || a.loading != "" || a.settingsUI.over {
		s.dismiss()
		return
	}
	for {
		v, ok := gtx.Event(pointer.Filter{Target: &s.zone, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		e := v.(pointer.Event)
		if e.Kind == pointer.Cancel || e.Source == pointer.Mouse && e.Kind == pointer.Leave {
			s.zoneHover = false
			s.deferLeave(gtx)
		} else if e.Source == pointer.Mouse && e.Kind == pointer.Enter {
			s.zoneHover, s.leave = true, time.Time{}
		}
	}
	for {
		v, ok := gtx.Event(pointer.Filter{Target: &s.away, Kinds: pointer.Press})
		if !ok {
			break
		}
		e := v.(pointer.Event)
		if !e.Position.Round().In(s.rect) && !(s.touching && s.pointerID == e.PointerID) {
			s.dismiss()
		}
	}
	if !s.heldOpen && !s.triggerHover && !s.zoneHover && !s.leave.IsZero() && !gtx.Now.Before(s.leave) {
		s.dismiss()
	}
	if !s.opened {
		return
	}
	// Reuse the Home index (populated at tablet start). Start at most one
	// scan if the notebook was opened before Home ever initialized.
	if a.homeUI.cache == nil {
		a.scanNotesMode(false)
	}
	v := gtx.Constraints.Max
	gap := gtx.Dp(10)
	top := max(gtx.Dp(59), studyHead+gtx.Dp(3))
	if s.right && !a.tourUI.actions.Empty() {
		top = a.tourUI.actions.Min.Y + gtx.Dp(45)
	}
	width := min(gtx.Dp(276), v.X-2*gap)
	height := min(gtx.Dp(314), v.Y-top-gap, max(gtx.Dp(160), v.Y/2))
	if width < gtx.Dp(140) || height < gtx.Dp(120) {
		s.dismiss()
		return
	}
	x := gap
	if s.right {
		x = v.X - width - gap
		// A vertical toolbar remains usable alongside this drawer.
		if rail := a.tourUI.actions; !rail.Empty() && rail.Dy() > rail.Dx() {
			x = max(gap, rail.Min.X-width-gtx.Dp(6))
		}
	}
	s.rect = image.Rect(x, top, x+width, top+height)
	{
		// Passive outside presses close a pinned touch drawer without
		// turning an overlay into a dead area of the reading canvas.
		pass := pointer.PassOp{}.Push(gtx.Ops)
		area := clip.Rect{Max: v}.Push(gtx.Ops)
		event.Op(gtx.Ops, &s.away)
		area.Pop()
		pass.Pop()
	}
	defer op.Offset(s.rect.Min).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(s.rect.Size())
	surface(g, image.Rectangle{Max: g.Constraints.Max}, g.Dp(14))
	// This clip is a parent of the row hit areas. Its Enter/Leave
	// therefore still arrive when the pen is over a clickable child.
	defer clip.Rect{Max: g.Constraints.Max}.Push(g.Ops).Pop()
	event.Op(g.Ops, &s.zone)
	if s.close.Clicked(g) {
		s.dismiss()
		a.redraw()
		return
	}
	s.updateNotebookTab(g)
	layout.Flex{Axis: layout.Vertical}.Layout(g,
		layout.Rigid(func(g C) D {
			return layout.Inset{Left: 14, Top: 4, Right: 5}.Layout(g, func(g C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(g,
					layout.Flexed(1, func(g C) D { return a.title(g, "LIBRARY") }),
					layout.Rigid(func(g C) D { return a.iconBtn(g, &s.close, gClose, false, "Close Library switcher") }),
				)
			})
		}),
		layout.Rigid(func(g C) D {
			return layout.Inset{Left: 9, Right: 9, Bottom: 5}.Layout(g, func(g C) D {
				return layout.Flex{}.Layout(g,
					layout.Rigid(func(g C) D { return a.chip(g, &s.recent, "Recent", !s.allFiles) }),
					layout.Rigid(func(g C) D { return a.libraryAllTab(g) }))
			})
		}),
		layout.Flexed(1, func(g C) D { return a.librarySwitcherRows(g) }),
	)
}

// Hover only changes the shown tab; a row still requires a separate tap.
// A brief dwell filters out incidental passes on the way to a recent row.
func (s *librarySwitcher) updateNotebookTab(g C) {
	for {
		v, ok := g.Event(pointer.Filter{Target: &s.allTab, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		e := v.(pointer.Event)
		switch {
		case e.Kind == pointer.Enter && e.Source == pointer.Mouse && e.Buttons == 0 && !e.PenContact:
			if !s.allFiles {
				s.allHoverAt = g.Now.Add(libraryTabHoverDelay)
				g.Execute(op.InvalidateCmd{At: s.allHoverAt})
			}
		case e.Kind == pointer.Cancel || e.Kind == pointer.Leave && e.Source == pointer.Mouse:
			s.allHoverAt = time.Time{}
		}
	}
	hover := !s.allHoverAt.IsZero() && !g.Now.Before(s.allHoverAt)
	if s.recent.Clicked(g) {
		hover = false
		s.allHoverAt = time.Time{}
		if s.allFiles {
			s.allFiles, s.list.Position = false, layout.Position{}
		}
	}
	if s.all.Clicked(g) || hover {
		s.allHoverAt = time.Time{}
		if !s.allFiles {
			s.allFiles, s.list.Position = true, layout.Position{}
		}
	}
}

func (a *App) libraryAllTab(g C) D {
	s := &a.librarySwitch
	d := a.chip(g, &s.all, "All notebooks", s.allFiles)
	// The chip's spacer is deliberately not a hover target.
	target := image.Pt(d.Size.X-g.Dp(6), d.Size.Y-g.Dp(6))
	if target.X > 0 && target.Y > 0 {
		defer pointer.PassOp{}.Push(g.Ops).Pop()
		defer clip.Rect{Max: target}.Push(g.Ops).Pop()
		event.Op(g.Ops, &s.allTab)
	}
	return d
}

func (a *App) librarySwitcherRows(gtx C) D {
	s := &a.librarySwitch
	n := len(a.cfg.Recent)
	if s.allFiles {
		n = len(a.homeUI.all)
	}
	if n == 0 {
		label := "No recent notebooks"
		if s.allFiles {
			label = "No local notebooks"
		}
		return layout.Inset{Left: 14, Top: 8}.Layout(gtx, func(g C) D { return a.text(g, label, cMuted, 12) })
	}
	s.list.Axis = layout.Vertical
	if s.rows == nil {
		s.rows = make(map[string]*widget.Clickable)
	}
	return material.List(a.th, &s.list).Layout(gtx, n, func(g C, i int) D {
		var path, name string
		// Do not rebuild or sort the Library list for hover. The Gio list
		// only lays out the visible rows and reuses their tap targets.
		if s.allFiles {
			note := a.homeUI.all[i]
			path, name = note.path, note.name
		} else {
			path = a.cfg.Recent[i]
			name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		btn := s.rows[path]
		if btn == nil {
			btn = new(widget.Clickable)
			s.rows[path] = btn
		}
		current := a.path != "" && filepath.Clean(a.path) == filepath.Clean(path)
		if btn.Clicked(g) && !current {
			s.dismiss()
			a.drainCloseDraft(g)
			if a.pageNotesActive() {
				a.pane.drainCloseDraft(g)
			}
			a.openLibrarySibling(path)
		}
		return btn.Layout(g, func(g C) D {
			semantic.Button.Add(g.Ops)
			semantic.DescriptionOp(name).Add(g.Ops)
			semantic.SelectedOp(current).Add(g.Ops)
			fill := cText
			if current {
				fill = cAccent
			}
			line := material.Body2(a.th, name)
			line.MaxLines, line.Color = 1, fill
			g.Constraints.Min.X = g.Constraints.Max.X
			row := recordWidget(g, func(g C) D {
				return layout.Inset{Top: 10, Bottom: 10, Left: 14, Right: 13}.Layout(g, func(g C) D {
					dir, err := filepath.Rel(a.cfg.Dir(), filepath.Dir(path))
					if err != nil || dir == "." || strings.HasPrefix(dir, "..") {
						return line.Layout(g)
					}
					sub := material.Caption(a.th, filepath.ToSlash(dir))
					sub.MaxLines, sub.Color = 1, cMuted
					return layout.Flex{Axis: layout.Vertical}.Layout(g, layout.Rigid(line.Layout), layout.Rigid(sub.Layout))
				})
			})
			if btn.Hovered() || btn.Pressed() {
				r := image.Rectangle{Max: row.dims.Size}.Inset(g.Dp(2))
				paint.FillShape(g.Ops, cSurface2, clip.UniformRRect(r, g.Dp(7)).Op(g.Ops))
			}
			row.call.Add(g.Ops)
			return row.dims
		})
	})
}
