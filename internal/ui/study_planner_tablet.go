//go:build (android && dottablet) || tabletpreview

package ui

import (
	"errors"
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"
	"unicode"

	"dot/internal/settings"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const studyReminderFormat = "2006-01-02 15:04"
const maxStudyReminders = 16

var studyBreakChoices = [...]int{0, 15, 25, 45}

type studyPlannerState struct {
	breakButtons                     [len(studyBreakChoices)]widget.Clickable
	manage, close, add, save, cancel widget.Clickable
	editButtons, removeButtons       [maxStudyReminders]widget.Clickable
	open, editing, focus             bool
	index                            int
	title, when                      widget.Editor
	problem                          string
	list                             widget.List
	last                             time.Time
	elapsed                          time.Duration
	active                           bool
	interval                         int
	lastAnnounced                    time.Time
}

func (a *App) studyPlannerOwner() *App {
	if a.backupParent != nil {
		return a.backupParent
	}
	if a.pageNotesParent != nil {
		return a.pageNotesParent
	}
	return a
}

func (a *App) studyPlannerRows(rows []setting) []setting {
	if !touchUI {
		return rows
	}
	s := &a.studyPlanner
	return append(rows,
		setting{"Study break", "Counts foreground time in a notebook, not Home or another app.", func(g C) D {
			owner := a.studyPlannerOwner()
			ch := make([]segment, 0, len(studyBreakChoices))
			for i, n := range studyBreakChoices {
				l := "Off"
				if n != 0 {
					l = strconv.Itoa(n) + " min"
				}
				button := &s.breakButtons[i]
				if button.Clicked(g) && owner.cfg.StudyBreakMinutes != n {
					cfg := owner.collectSettings()
					cfg.StudyBreakMinutes = n
					if err := settings.Save(cfg); err != nil {
						a.notify("Couldn't save study break setting")
					} else {
						owner.cfg.StudyBreakMinutes = n
						if owner.pane != nil {
							owner.pane.cfg.StudyBreakMinutes = n
						}
					}
				}
				ch = append(ch, segment{button, l, owner.cfg.StudyBreakMinutes == n})
			}
			return segmented(g, a, ch)
		}},
		setting{"Test reminders", "Shown inside Dot while it is open, or the next time you open it. No background alerts.", func(g C) D {
			owner := a.studyPlannerOwner()
			if s.manage.Clicked(g) {
				owner.studyPlanner.open = true
				owner.studyPlanner.editing = false
				g.Execute(op.InvalidateCmd{})
			}
			return a.flatButton(g, &s.manage, gSetup, "Manage…", false)
		}},
	)
}

// step is independent of frame density. There is no goroutine or recurring
// poll; only a single scheduled frame when the enabled interval is due.
func (s *studyPlannerState) step(now time.Time, foreground bool, interval int) (time.Time, bool) {
	if interval != s.interval {
		s.elapsed, s.active, s.interval = 0, false, interval
	}
	if !foreground || interval <= 0 || interval > 120 {
		s.pause(now)
		return time.Time{}, false
	}
	if s.active && now.After(s.last) {
		s.elapsed += now.Sub(s.last)
	}
	s.last, s.active = now, true
	total := time.Duration(interval) * time.Minute
	if s.elapsed >= total {
		s.elapsed = 0
		return now.Add(total), true
	}
	return now.Add(total - s.elapsed), false
}

func (s *studyPlannerState) pause(now time.Time) {
	if s.active && now.After(s.last) {
		s.elapsed += now.Sub(s.last)
	}
	s.active = false
}

func (a *App) studyPlannerBlur(now time.Time) { a.studyPlanner.pause(now) }

func (a *App) studyPlannerTick(gtx C, focused bool) {
	if !touchUI {
		return
	}
	s := &a.studyPlanner
	now := gtx.Now
	next, dueBreak := s.step(now, tabletNotebookForeground(a, focused), a.cfg.StudyBreakMinutes)
	if !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	if dueBreak {
		a.notify("Time for a short study break")
		gtx.Execute(op.InvalidateCmd{})
	}
	if !focused {
		return
	}
	overdue, nextReminder := studyReminderSchedule(a.cfg.TestReminders, now)
	if !nextReminder.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: nextReminder})
	}
	// One prompt per due date/time while focused; all overdue items remain in
	// the planner until the user completes or removes them.
	if overdue.UnixAt > 0 && s.lastAnnounced.Unix() != overdue.UnixAt {
		s.lastAnnounced = time.Unix(overdue.UnixAt, 0)
		title := []rune(overdue.Title)
		if len(title) > 55 {
			title = append(title[:55], '…')
		}
		a.notify("Test reminder · " + string(title))
		gtx.Execute(op.InvalidateCmd{})
	}
	a.studyPlannerPanel(gtx)
}

func studyReminderSchedule(items []settings.TestReminder, now time.Time) (due settings.TestReminder, next time.Time) {
	for i := 0; i < min(len(items), maxStudyReminders); i++ {
		v := items[i]
		if v.UnixAt <= 0 {
			continue
		}
		date := time.Unix(v.UnixAt, 0)
		if !date.After(now) {
			if v.UnixAt > due.UnixAt {
				due = v
			}
			continue
		}
		if next.IsZero() || date.Before(next) {
			next = date
		}
	}
	return due, next
}

func newStudyReminder(title, when string, now time.Time) (settings.TestReminder, error) {
	title = strings.TrimSpace(title)
	n := 0
	for _, r := range title {
		n++
		if unicode.IsControl(r) {
			return settings.TestReminder{}, errors.New("Use a single-line title")
		}
	}
	if n == 0 || n > 80 {
		return settings.TestReminder{}, errors.New("Enter a title up to 80 characters")
	}
	v, err := time.ParseInLocation(studyReminderFormat, strings.TrimSpace(when), now.Location())
	if err != nil || v.Format(studyReminderFormat) != strings.TrimSpace(when) {
		return settings.TestReminder{}, errors.New("Use local date and time: YYYY-MM-DD HH:MM")
	}
	if !v.After(now) {
		return settings.TestReminder{}, errors.New("Choose a time in the future")
	}
	return settings.TestReminder{Title: title, UnixAt: v.Unix()}, nil
}

func (a *App) setStudyReminders(items []settings.TestReminder) bool {
	cfg := a.collectSettings()
	cfg.TestReminders = items
	if settings.Save(cfg) != nil {
		a.studyPlanner.problem = "Couldn't save the reminder"
		return false
	}
	a.cfg.TestReminders = items
	if a.pane != nil {
		a.pane.cfg.TestReminders = items
	}
	return true
}

func (s *studyPlannerState) beginReminder(index int, value settings.TestReminder, now time.Time) {
	s.index, s.editing, s.focus, s.problem = index, true, true, ""
	s.title.SingleLine, s.when.SingleLine = true, true
	s.title.SetText(value.Title)
	when := ""
	if value.UnixAt > 0 {
		when = time.Unix(value.UnixAt, 0).In(now.Location()).Format(studyReminderFormat)
	}
	s.when.SetText(when)
}

func (a *App) studyPlannerOpen() bool { return a.studyPlanner.open }

func (a *App) closeStudyPlanner() { a.studyPlanner.open, a.studyPlanner.editing = false, false }

func (a *App) studyPlannerPanel(gtx C) {
	s := &a.studyPlanner
	if !s.open {
		return
	}
	maximum := gtx.Constraints.Max
	if maximum.X < gtx.Dp(200) || maximum.Y < gtx.Dp(186) {
		return
	}
	if s.close.Clicked(gtx) {
		gtx.Execute(key.SoftKeyboardCmd{Show: false})
		a.closeStudyPlanner()
		return
	}
	n := min(len(a.cfg.TestReminders), maxStudyReminders)
	if !s.editing {
		if s.add.Clicked(gtx) && n < maxStudyReminders {
			s.beginReminder(-1, settings.TestReminder{}, gtx.Now)
		}
		for i := 0; i < n; i++ {
			if s.editButtons[i].Clicked(gtx) {
				s.beginReminder(i, a.cfg.TestReminders[i], gtx.Now)
				break
			}
			if s.removeButtons[i].Clicked(gtx) {
				entries := append([]settings.TestReminder{}, a.cfg.TestReminders[:n]...)
				a.setStudyReminders(append(entries[:i], entries[i+1:]...))
				n = min(len(a.cfg.TestReminders), maxStudyReminders)
				break
			}
		}
	}
	if s.editing {
		if s.focus {
			gtx.Execute(key.FocusCmd{Tag: &s.title})
			s.focus = false
		}
		if s.cancel.Clicked(gtx) {
			s.editing, s.problem = false, ""
			gtx.Execute(key.SoftKeyboardCmd{Show: false})
		}
		if s.save.Clicked(gtx) {
			r, err := newStudyReminder(s.title.Text(), s.when.Text(), gtx.Now.In(time.Local))
			if err != nil {
				s.problem = err.Error()
			} else {
				entries := append([]settings.TestReminder{}, a.cfg.TestReminders[:n]...)
				if s.index >= 0 && s.index < n {
					entries[s.index] = r
				} else if s.index < 0 && n < maxStudyReminders {
					entries = append(entries, r)
				}
				if a.setStudyReminders(entries) {
					s.editing, s.problem = false, ""
					gtx.Execute(key.SoftKeyboardCmd{Show: false})
					n = len(entries)
				}
			}
		}
	}
	full := image.Rectangle{Max: maximum}
	paint.FillShape(gtx.Ops, color.NRGBA{A: 0x90}, clip.Rect(full).Op())
	block(gtx, full, 0)
	size := image.Pt(min(maximum.X-gtx.Dp(20), gtx.Dp(490)), min(maximum.Y-gtx.Dp(20), gtx.Dp(420)))
	defer offset(gtx, (maximum.X-size.X)/2, (maximum.Y-size.Y)/2).Pop()
	gtx.Constraints = layout.Exact(size)
	surface(gtx, image.Rectangle{Max: size}, gtx.Dp(14))
	defer clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops).Pop()
	layout.UniformInset(12).Layout(gtx, func(g C) D {
		s.list.Axis = layout.Vertical
		return layout.Flex{Axis: layout.Vertical}.Layout(g,
			layout.Rigid(func(g C) D {
				return a.pageTitle(g, "Test reminders", "Local to this app", func(g C) D { return a.iconBtn(g, &s.close, gClose, false, "Close test reminders") })
			}),
			layout.Flexed(1, func(g C) D {
				if s.editing {
					return a.studyReminderEditor(g)
				}
				if n == 0 {
					return a.text(g, "No test reminders", cMuted, 13)
				}
				return a.scroll(&s.list).Layout(g, n, func(g C, i int) D {
					r := a.cfg.TestReminders[i]
					date := time.Unix(r.UnixAt, 0).Local()
					tail := date.Format(studyReminderFormat)
					if !date.After(g.Now) {
						tail = "Due · " + tail
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(g,
						layout.Rigid(func(g C) D { return a.text(g, r.Title, cText, 15) }),
						layout.Rigid(func(g C) D { return a.text(g, tail, cMuted, 12) }),
						layout.Rigid(func(g C) D {
							return flowGap(g, 6,
								func(g C) D { return a.flatButton(g, &s.editButtons[i], gPen, "Edit", false) },
								func(g C) D { return a.flatButton(g, &s.removeButtons[i], gClose, "Remove", false) })
						}),
					)
				})
			}),
			layout.Rigid(func(g C) D {
				if s.editing || n >= maxStudyReminders {
					return D{}
				}
				return a.flatButton(g, &s.add, gAdd, "New test reminder", false)
			}),
		)
	})
}

func (a *App) studyReminderEditor(gtx C) D {
	s := &a.studyPlanner
	editor := func(ed *widget.Editor, label string) layout.Widget {
		return func(g C) D {
			e := material.Editor(a.th, ed, label)
			e.Color, e.HintColor = cText, cMuted
			return layout.Inset{Top: 6, Bottom: 6}.Layout(g, e.Layout)
		}
	}
	// This panel's editors are existing widgets; their input identities do
	// not change. Use the persistent scroll position for short IME viewports.
	return a.scroll(&s.list).Layout(gtx, 4, func(g C, i int) D {
		switch i {
		case 0:
			return editor(&s.title, "Test title")(g)
		case 1:
			return editor(&s.when, "YYYY-MM-DD HH:MM (local)")(g)
		case 2:
			return a.text(g, s.problem, cDanger, 12)
		default:
			return flowGap(g, 6,
				func(g C) D { return a.flatButton(g, &s.save, gDone, "Save", false) },
				func(g C) D { return a.flatButton(g, &s.cancel, gClose, "Cancel", false) })
		}
	})
}
