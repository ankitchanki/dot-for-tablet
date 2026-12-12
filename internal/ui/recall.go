package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"dot/internal/document"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var gRecall = iconGlyph(icons.SocialSchool)

const recallMissingDraft = "Add a question and its answer."

type recallMode uint8

const (
	recallOff recallMode = iota
	recallCreate
	recallReview
)

type recallDialogState struct {
	mode                                       recallMode
	open, openPages, fromSelection, done, save widget.Clickable
	prev, next, reveal, source, remove         widget.Clickable
	prompt, answer                             widget.Editor
	body                                       widget.List
	page                                       *document.Page
	x, y                                       float32
	index                                      int
	revealed, confirm, closing                 bool
	problem                                    string
}

func (a *App) openRecallReview(gtx C) {
	a.recall.mode, a.recall.index = recallReview, 0
	a.recall.resetCard()
	a.showMenu = false
	gtx.Execute(op.InvalidateCmd{})
}

func (s *recallDialogState) resetCard() {
	s.revealed, s.confirm, s.problem = false, false, ""
	s.body = widget.List{List: layout.List{Axis: layout.Vertical}}
}

func (a *App) startRecall(gtx C) {
	p, region, ok := a.cv.SelectedHighlight()
	if !ok {
		return
	}
	if (a.path != "" && !document.IsDott(a.path)) || (a.path == "" && a.newExt() != ".dott") {
		a.notify("Save a .dott copy before adding revision cards.")
		return
	}
	if len(a.doc.RecallCards) >= document.MaxRecallCards {
		a.notify("This notebook has reached its revision card limit.")
		return
	}
	s := &a.recall
	s.mode, s.page = recallCreate, p
	s.x = max(0, min(p.Width, (region.Min.X+region.Max.X)/2))
	s.y = max(0, min(p.Height, (region.Min.Y+region.Max.Y)/2))
	s.resetCard()
	s.prompt = widget.Editor{SingleLine: true, MaxLen: document.MaxRecallPrompt}
	s.answer = widget.Editor{MaxLen: document.MaxRecallAnswer}
	a.showMenu = false
	// Do not show the software keyboard just from entering the dialog.
	// The reader can tap either field, and Back dismisses the IME first.
	gtx.Execute(op.InvalidateCmd{})
}

func (a *App) exitRecall(gtx C) {
	a.recall.mode, a.recall.page = recallOff, nil
	a.recall.prompt, a.recall.answer = widget.Editor{}, widget.Editor{}
	a.recall.resetCard()
	gtx.Execute(key.FocusCmd{})
	gtx.Execute(op.InvalidateCmd{})
}

func (a *App) saveRecall() bool {
	s := &a.recall
	prompt, answer := strings.TrimSpace(s.prompt.Text()), strings.TrimSpace(s.answer.Text())
	if prompt == "" || answer == "" {
		s.problem = recallMissingDraft
		return false
	}
	for _, p := range a.doc.Pages {
		if p != s.page {
			continue
		}
		c := document.RecallCard{Prompt: prompt, Answer: answer, Source: document.LinkToPage(p), X: s.x, Y: s.y}
		if len(a.doc.RecallCards) >= document.MaxRecallCards || !c.Valid() {
			break
		}
		a.hist.Do(a.doc, document.RecallEdit{Card: c, Index: len(a.doc.RecallCards)})
		a.doSave(false, true)
		return true
	}
	s.problem = "The source is unavailable or the card limit was reached."
	return false
}

func (a *App) recallEntryClicks(gtx C) {
	if !touchUI {
		return
	}
	s := &a.recall
	if (a.showMenu && s.open.Clicked(gtx)) || (a.showPages && s.openPages.Clicked(gtx)) {
		a.openRecallReview(gtx)
	}
	if s.fromSelection.Clicked(gtx) && s.mode == recallOff {
		a.startRecall(gtx)
	}
}

func (a *App) recallDialog(gtx C) {
	if !touchUI {
		return
	}
	s := &a.recall
	if s.mode == recallOff {
		return
	}
	if s.closing || s.done.Clicked(gtx) {
		s.closing = false
		a.exitRecall(gtx)
		return
	}
	if s.mode == recallCreate {
		if s.problem == recallMissingDraft && strings.TrimSpace(s.prompt.Text()) != "" && strings.TrimSpace(s.answer.Text()) != "" {
			s.problem = ""
		}
		if s.save.Clicked(gtx) && a.saveRecall() {
			a.exitRecall(gtx)
			a.notify("Revision card added")
			return
		}
	} else if n := len(a.doc.RecallCards); n > 0 {
		s.index = max(0, min(n-1, s.index))
		switch {
		case s.prev.Clicked(gtx):
			s.index = max(0, s.index-1)
			s.resetCard()
		case s.next.Clicked(gtx):
			s.index = min(n-1, s.index+1)
			s.resetCard()
		case s.reveal.Clicked(gtx):
			s.revealed = !s.revealed
			s.confirm = false
		case s.source.Clicked(gtx):
			if a.cv.JumpToRecallSource(a.doc.RecallCards[s.index]) {
				a.showPages = false
				a.exitRecall(gtx)
				return
			}
			s.problem = "That source page is no longer in this notebook."
		case s.remove.Clicked(gtx):
			if !s.confirm {
				s.confirm = true
				break
			}
			a.hist.Do(a.doc, document.RecallEdit{Card: a.doc.RecallCards[s.index], Index: s.index, Delete: true})
			s.index = min(max(0, n-2), s.index)
			s.resetCard()
			a.doSave(false, true)
		}
	}
	screen := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, color.NRGBA{A: 126}, clip.Rect{Max: screen}.Op())
	block(gtx, image.Rectangle{Max: screen}, 0)
	at(gtx, layout.Center, layout.Inset{Top: 8, Bottom: 8, Left: 8, Right: 8}, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(438))
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(420))
		gtx.Constraints.Min = image.Point{}
		return card(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(g C) D { return a.recallHeader(g) }),
				layout.Flexed(1, func(g C) D {
					g.Constraints.Min.Y = 0
					return material.List(a.th, &s.body).Layout(g, 1, func(g C, _ int) D {
						if s.mode == recallCreate {
							return a.recallDraft(g)
						}
						return a.recallQuestion(g)
					})
				}),
				layout.Rigid(func(g C) D { return a.recallFooter(g) }),
			)
		})
	})
}

func (a *App) recallHeader(gtx C) D {
	s := &a.recall
	title := "Revision cards"
	if s.mode == recallCreate {
		title = "Make a revision card"
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(g C) D { return a.text(g, title, cText, 17) }),
		layout.Rigid(func(g C) D { return a.recallIcon(g, &s.done, gClose, "Close revision cards") }),
	)
}

func (a *App) recallDraft(gtx C) D {
	s := &a.recall
	edit := func(field *widget.Editor, hint string, top unit.Dp) layout.FlexChild {
		return layout.Rigid(func(g C) D {
			return layout.Inset{Top: top, Bottom: 5, Left: 5, Right: 5}.Layout(g, func(g C) D {
				g.Constraints.Min.X = g.Constraints.Max.X
				pad := layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}
				record := op.Record(g.Ops)
				d := pad.Layout(g, func(g C) D {
					e := material.Editor(a.th, field, hint)
					e.Color, e.HintColor = cText, cMuted
					return e.Layout(g)
				})
				call := record.Stop()
				paint.FillShape(g.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: d.Size}, g.Dp(8)).Op(g.Ops))
				call.Add(g.Ops)
				return d
			})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(g C) D {
			return a.text(g, "Write a question and answer about your highlight. The card links back here.", cMuted, 13)
		}),
		edit(&s.prompt, "Question", 8),
		edit(&s.answer, "Answer (hidden during recall)", 3),
		layout.Rigid(func(g C) D { return a.text(g, s.problem, cDanger, 12) }),
	)
}

func (a *App) recallQuestion(gtx C) D {
	s := &a.recall
	n := len(a.doc.RecallCards)
	if n == 0 {
		return a.text(gtx, "No cards yet. Select a highlight, then tap the revision card icon.", cMuted, 14)
	}
	card := a.doc.RecallCards[s.index]
	answer, answerColor := "Try recalling the answer before revealing it.", cMuted
	if s.revealed {
		answer, answerColor = card.Answer, cText
	}
	sourceName := "Source page removed"
	if i := document.LinkedPage(a.doc.Pages, card.Source); i >= 0 {
		sourceName = "Source page " + strconv.Itoa(i+1)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(g C) D {
			return a.text(g, strconv.Itoa(s.index+1)+" / "+strconv.Itoa(n)+"  ·  "+sourceName, cMuted, 12)
		}),
		layout.Rigid(func(g C) D {
			return layout.Inset{Top: 10, Bottom: 8}.Layout(g, func(g C) D { return a.text(g, card.Prompt, cText, 16) })
		}),
		layout.Rigid(func(g C) D { return a.text(g, answer, answerColor, 14) }),
		layout.Rigid(func(g C) D { return a.text(g, s.problem, cDanger, 12) }),
	)
}

func (a *App) recallFooter(gtx C) D {
	s := &a.recall
	if s.mode == recallCreate {
		return layout.E.Layout(gtx, func(g C) D { return a.chip(g, &s.save, "Save card", true) })
	}
	n := len(a.doc.RecallCards)
	if n == 0 {
		return D{}
	}
	reveal := "Reveal answer"
	if s.revealed {
		reveal = "Hide answer"
	}
	card := a.doc.RecallCards[s.index]
	// Keep both rows usable at narrow width, including NEXT and CLOSE.
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(g C) D {
			return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(g,
				layout.Rigid(func(g C) D { return a.chip(g, &s.reveal, reveal, true) }),
				layout.Rigid(func(g C) D {
					if document.LinkedPage(a.doc.Pages, card.Source) < 0 {
						return D{}
					}
					return a.chip(g, &s.source, "Go to source", false)
				}),
			)
		}),
		layout.Rigid(func(g C) D {
			return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(g,
				layout.Rigid(func(g C) D {
					if s.index <= 0 {
						return D{}
					}
					return a.recallIcon(g, &s.prev, gLeft, "Previous card")
				}),
				layout.Rigid(func(g C) D {
					if s.confirm {
						return a.chip(g, &s.remove, "Confirm remove", false)
					}
					return a.recallIcon(g, &s.remove, gDelete, "Remove card")
				}),
				layout.Rigid(func(g C) D {
					if s.index+1 >= n {
						return D{}
					}
					return a.recallIcon(g, &s.next, gRight, "Next card")
				}),
			)
		}),
	)
}

// Keep this check independent of platform state so tests can use the
// actual selection affordance.
func (a *App) hasRecallSource() bool {
	_, _, ok := a.cv.SelectedHighlight()
	return ok
}

func (a *App) recallIcon(gtx C, button *widget.Clickable, draw glyph, label string) D {
	return a.iconBtn(gtx, button, func(g C, size int, col color.NRGBA) {
		semantic.LabelOp(label).Add(g.Ops)
		draw(g, size, col)
	}, false, label)
}
