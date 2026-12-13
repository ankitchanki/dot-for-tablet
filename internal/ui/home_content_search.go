package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type libraryContentSearch struct {
	open, busy, focus     bool
	start, cancel, submit widget.Clickable
	query                 widget.Editor
	list                  widget.List
	ctx                   context.Context
	stop                  context.CancelFunc
	hits                  []libraryContentHit
	status                string
}

func (a *App) closeLibraryContentSearch() {
	s := &a.homeUI.contentSearch
	if s.stop != nil {
		s.stop()
	}
	s.stop, s.ctx = nil, nil
	s.open, s.focus = false, false
	s.hits = nil
	s.query.SetText("")
}

func (a *App) homeContentSearchClicks(gtx C) bool {
	if !tabletHomePenPreview {
		return false
	}
	s := &a.homeUI.contentSearch
	if !s.open {
		if a.homePage() == "notebooks" && s.start.Clicked(gtx) {
			s.open, s.focus, s.status = true, true, ""
			s.query.SingleLine, s.query.Submit = true, true
			s.query.SetText(strings.TrimSpace(a.homeUI.search.Text()))
			s.query.SetCaret(0, s.query.Len())
			return true
		}
		return false
	}
	if s.cancel.Clicked(gtx) {
		a.closeLibraryContentSearch()
		return true
	}
	if _, ok := gtx.Event(key.Filter{Focus: &s.query, Name: key.NameEscape}); ok {
		a.closeLibraryContentSearch()
		return true
	}
	if s.busy {
		return true
	}
	start := s.submit.Clicked(gtx)
	for {
		ev, ok := s.query.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			start = true
		}
	}
	if start {
		a.runLibraryContentSearch()
		return true
	}
	for i := range s.hits {
		if s.hits[i].click.Clicked(gtx) {
			entry, page := s.hits[i].entry, s.hits[i].page
			a.closeLibraryContentSearch()
			a.openAsync(entry.path, func() {
				if page >= 0 && a.path == entry.path && page < len(a.doc.Pages) {
					a.cv.ScrollToPage(page)
				}
			})
			return true
		}
	}
	return true
}

func (a *App) runLibraryContentSearch() {
	h := &a.homeUI
	s := &h.contentSearch
	phrase := strings.TrimSpace(s.query.Text())
	n := utf8.RuneCountInString(phrase)
	if n < 2 || n > 120 {
		s.status = "Enter a word or phrase (2–120 characters)."
		return
	}
	files := make([]libraryContentEntry, 0, min(len(h.all), librarySearchFiles+1))
	for _, n := range h.all {
		files = append(files, libraryContentEntry{path: n.path, name: n.name})
		if len(files) > librarySearchFiles {
			break
		}
	}
	root := a.cfg.Dir()
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	s.ctx, s.stop, s.busy = ctx, stop, true
	s.status, s.hits = "Searching local files…", nil
	s.list.Position = layout.Position{}
	a.async(func() func() {
		hits, limited := searchLibraryText(ctx, root, phrase, files)
		stop()
		return func() {
			s.busy = false
			if s.ctx != ctx || !s.open {
				return
			}
			s.hits = hits
			if len(hits) == 0 {
				s.status = "No matches in the readable text scanned."
			} else {
				s.status = fmt.Sprintf("%d %s with matches", len(hits), plural2(len(hits), "file", "files"))
			}
			if limited {
				s.status += " · Some files or pages were not scanned within the search limits."
			}
		}
	})
}

func (a *App) libraryContentSearchDialog(gtx C) {
	s := &a.homeUI.contentSearch
	if !tabletHomePenPreview || !s.open {
		return
	}
	paint.FillShape(gtx.Ops, color.NRGBA{A: 0x95}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0)
	at(gtx, layout.Center, layout.UniformInset(12), func(g C) D {
		g.Constraints.Max.X = min(g.Constraints.Max.X, g.Dp(520))
		return card(g, func(g C) D {
			return layout.UniformInset(9).Layout(g, func(g C) D {
				s.list.Axis = layout.Vertical
				rows := []layout.Widget{
					func(g C) D { return a.text(g, "Search inside files", cText, 18) },
					func(g C) D {
						return a.text(g, "Local typed text and selectable PDF text only. No handwriting or image-only OCR.", cMuted, 12)
					},
					func(g C) D {
						e := material.Editor(a.th, &s.query, "Word or phrase")
						e.Color, e.HintColor, e.TextSize = cText, cMuted, unit.Sp(14)
						return e.Layout(g)
					},
					func(g C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(g,
							layout.Rigid(func(g C) D { return a.flatButton(g, &s.cancel, gClose, "Close", false) }),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(g C) D {
								if s.busy {
									return D{}
								}
								return a.flatButton(g, &s.submit, gSearch, "Search", true)
							}))
					},
					func(g C) D {
						if s.status == "" {
							return D{}
						}
						return a.text(g, s.status, cMuted, 12)
					},
				}
				d := a.scroll(&s.list).Layout(g, len(rows)+len(s.hits), func(g C, i int) D {
					if i < len(rows) {
						return layout.Inset{Bottom: 6}.Layout(g, rows[i])
					}
					hit := &s.hits[i-len(rows)]
					label := hit.entry.name
					if hit.page >= 0 {
						label += fmt.Sprintf(" · Page %d", hit.page+1)
					}
					return layout.Inset{Top: 6, Bottom: 4}.Layout(g, func(g C) D {
						return hit.click.Layout(g, func(g C) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(g,
								layout.Rigid(func(g C) D { l := material.Body2(a.th, label); l.Color, l.MaxLines = cAccent, 1; return l.Layout(g) }),
								layout.Rigid(func(g C) D {
									l := material.Body2(a.th, hit.snippet)
									l.Color, l.TextSize, l.MaxLines = cText, unit.Sp(12), 3
									return l.Layout(g)
								}))
						})
					})
				})
				if s.focus {
					g.Execute(key.FocusCmd{Tag: &s.query})
					s.focus = false
				}
				return d
			})
		})
	})
}

func (a *App) homeLibraryPanelOpen() bool {
	h := &a.homeUI
	return tabletHomePenPreview && a.home && (h.contentSearch.open || h.folderTools.edit || h.tabletActions.menu)
}
func (a *App) closeHomeLibraryPanel() {
	h := &a.homeUI
	switch {
	case h.contentSearch.open:
		a.closeLibraryContentSearch()
	case h.folderTools.edit:
		if !h.folderTools.busy {
			h.folderTools.edit = false
		}
	case h.tabletActions.menu:
		h.tabletActions.menu = false
	}
}
