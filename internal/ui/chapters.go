package ui

import (
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/document"
)

type chapterButtons struct{ jump, edit widget.Clickable }
type chapterPanelState struct {
	on                                     bool
	draft                                  document.Chapter
	target                                 *document.Page
	title                                  widget.Editor
	list                                   widget.List
	rows                                   map[string]*chapterButtons
	open, add, save, cancel, remove, child widget.Clickable
}

func (a *App) chapterHeader(gtx C) D {
	if !touchUI {
		return D{}
	}
	s := &a.chapters
	if s.open.Clicked(gtx) {
		s.on = !s.on
		a.pdfOutline.active = false
		if !s.on {
			a.endChapterEdit(gtx)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Inset{Left: 14, Right: 8}.Layout(gtx, func(g C) D {
		label := "My chapters"
		if s.on {
			label = "Back to pages"
		}
		return a.chip(g, &s.open, label, s.on)
	})
}

func (a *App) startChapterEdit(gtx C, existing document.Chapter, parent string) {
	s := &a.chapters
	if existing.ID == "" {
		if (a.path == "" && a.newExt() != ".dott") || (a.path != "" && !document.IsDott(a.path)) {
			a.notify("Save and open a Dot notebook (.dott) copy to add chapters.")
			return
		}
		if len(a.doc.Chapters) >= document.MaxChapters {
			a.notify("This notebook has reached the chapter limit.")
			return
		}
		s.target = a.doc.Pages[a.cv.Current()]
		existing = document.Chapter{ID: document.NewChapterID(), Parent: parent}
	} else {
		s.target = nil // renaming a deleted page's bookmark is still permitted
	}
	s.draft = existing
	s.title = widget.Editor{SingleLine: true, MaxLen: document.MaxChapterTitle}
	s.title.SetText(existing.Title)
	gtx.Execute(op.InvalidateCmd{})
}

func (a *App) endChapterEdit(gtx C) {
	s := &a.chapters
	s.draft, s.target = document.Chapter{}, nil
	gtx.Execute(key.FocusCmd{})
	gtx.Execute(op.InvalidateCmd{})
}

func (a *App) saveChapter(gtx C) {
	s := &a.chapters
	c := s.draft
	c.Title = strings.TrimSpace(s.title.Text())
	if c.Title == "" {
		a.notify("Enter a chapter title.")
		return
	}
	if s.target != nil {
		for _, p := range a.doc.Pages {
			if p == s.target {
				c.Source = document.LinkToPage(p)
				break
			}
		}
		if c.Source == "" {
			a.notify("That page is no longer in the notebook.")
			return
		}
	}
	if err := a.doc.EditChapter(a.hist, c, false); err != nil {
		a.notify("Couldn't save the chapter. Check that its parent is still present.")
		return
	}
	a.endChapterEdit(gtx)
	a.doSave(false, true)
}

func (a *App) chapterList(gtx C) D {
	s := &a.chapters
	if s.add.Clicked(gtx) {
		a.startChapterEdit(gtx, document.Chapter{}, "")
	}
	if s.cancel.Clicked(gtx) {
		a.endChapterEdit(gtx)
	}
	if s.save.Clicked(gtx) && s.draft.ID != "" {
		a.saveChapter(gtx)
	}
	if s.remove.Clicked(gtx) && s.draft.Source != "" {
		if a.doc.EditChapter(a.hist, s.draft, true) == nil {
			a.doSave(false, true)
		}
		a.endChapterEdit(gtx)
	}
	if s.child.Clicked(gtx) && s.draft.Source != "" && s.draft.Parent == "" {
		a.startChapterEdit(gtx, document.Chapter{}, s.draft.ID)
	}
	return layout.Inset{Left: 11, Right: 7}.Layout(gtx, func(g C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(g,
			layout.Rigid(func(g C) D {
				if s.draft.ID == "" {
					return a.chip(g, &s.add, "Add chapter here", false)
				}
				label := "New chapter"
				if s.draft.Source != "" {
					label = "Edit bookmark"
				} else if s.draft.Parent != "" {
					label = "New subchapter"
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(g,
					layout.Rigid(func(g C) D { return a.text(g, label, cText, 13) }),
					layout.Rigid(func(g C) D { return studyField(a, g, &s.title, "Title") }),
					layout.Rigid(func(g C) D {
						return flowGap(g, 0,
							func(g C) D { return a.chip(g, &s.save, "Save", true) },
							func(g C) D { return a.chip(g, &s.cancel, "Cancel", false) })
					}),
					layout.Rigid(func(g C) D {
						if s.draft.Source == "" {
							return D{}
						}
						return a.chip(g, &s.remove, "Remove bookmark", false)
					}),
					layout.Rigid(func(g C) D {
						if s.draft.Source == "" || s.draft.Parent != "" {
							return D{}
						}
						return a.chip(g, &s.child, "Add subchapter here", false)
					}),
				)
			}),
			layout.Flexed(1, func(g C) D {
				cs := a.doc.Chapters
				if len(cs) == 0 {
					return a.text(g, "No personal chapters yet.", cMuted, 12)
				}
				children := make(map[string][]document.Chapter)
				for _, c := range cs {
					if c.Parent != "" {
						children[c.Parent] = append(children[c.Parent], c)
					}
				}
				order := make([]document.Chapter, 0, len(cs))
				for _, c := range cs {
					if c.Parent == "" {
						order = append(order, c)
						order = append(order, children[c.ID]...)
					}
				}
				if s.rows == nil {
					s.rows = make(map[string]*chapterButtons)
				}
				live := make(map[string]bool, len(cs))
				for _, c := range cs {
					live[c.ID] = true
				}
				for id := range s.rows {
					if !live[id] {
						delete(s.rows, id)
					}
				}
				s.list.Axis = layout.Vertical
				return material.List(a.th, &s.list).Layout(g, len(order), func(g C, i int) D {
					return a.chapterRow(g, order[i])
				})
			}),
		)
	})
}

func (a *App) chapterRow(gtx C, c document.Chapter) D {
	s := &a.chapters
	b := s.rows[c.ID]
	if b == nil {
		b = &chapterButtons{}
		s.rows[c.ID] = b
	}
	page := document.LinkedPage(a.doc.Pages, c.Source)
	if b.jump.Clicked(gtx) {
		if page >= 0 {
			a.cv.ScrollToPage(page)
		} else {
			a.notify("That page is no longer in the notebook.")
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	if b.edit.Clicked(gtx) {
		a.startChapterEdit(gtx, c, "")
	}
	pad := layout.Inset{Top: 2, Bottom: 2}
	if c.Parent != "" {
		pad.Left = 12
	}
	return pad.Layout(gtx, func(g C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(g,
			layout.Flexed(1, func(g C) D {
				return b.jump.Layout(g, func(g C) D {
					semantic.Button.Add(g.Ops)
					semantic.DescriptionOp("Go to " + c.Title).Add(g.Ops)
					where := "Page removed"
					if page >= 0 {
						where = "Page " + strconv.Itoa(page+1)
					}
					return layout.Inset{Top: 5, Bottom: 5}.Layout(g, func(g C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(g,
							layout.Rigid(func(g C) D {
								t := material.Body2(a.th, c.Title)
								t.Color, t.MaxLines = cText, 2
								return t.Layout(g)
							}),
							layout.Rigid(func(g C) D { return a.text(g, where, cMuted, 11) }),
						)
					})
				})
			}),
			layout.Rigid(func(g C) D {
				return a.iconBtnFeedback(g, &b.edit, gPen, false, "Edit "+c.Title, false)
			}),
		)
	})
}
