package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dot/internal/pdf"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type savedLibraryKind struct {
	mod  time.Time
	kind libraryFileKind
}
type libraryKindsUI struct {
	filter        libraryFileKind
	buttons       [4]widget.Clickable
	refresh       widget.Clickable
	cached        map[string]savedLibraryKind
	busy, partial bool
	cancel        context.CancelFunc
	ctx           context.Context
}

var libraryKindOptionsForHome = []struct {
	kind         libraryFileKind
	short, label string
}{
	{libraryKindUnknown, "All", "All saved files"},
	{libraryKindInk, "Ink notes", "Handwritten notebooks with saved pen strokes"},
	{libraryKindPlainPDF, "Plain PDFs", "PDFs with no saved annotation objects, or PDF notebooks without saved Dot notes"},
	{libraryKindPDFNotes, "PDF notes", "Annotated PDF files and notebooks with saved notes"},
}

func (a *App) homeKindFilterClicks(gtx C) bool {
	if !tabletHomePenPreview || a.homePage() != "notebooks" {
		return false
	}
	h := &a.homeUI
	s := &h.fileKinds
	for i, b := range libraryKindOptionsForHome {
		if s.buttons[i].Clicked(gtx) {
			if s.filter == b.kind {
				s.filter = libraryKindUnknown
			} else {
				s.filter = b.kind
			}
			h.reference.format, h.reference.notebooks = "", false
			h.list.Position = layout.Position{}
			if s.filter != libraryKindUnknown && !s.busy {
				a.scanLibraryKinds(false)
			}
			if s.filter == libraryKindUnknown && s.cancel != nil {
				s.cancel()
			}
			return true
		}
	}
	if s.filter != libraryKindUnknown && s.refresh.Clicked(gtx) {
		if !s.busy {
			a.scanLibraryKinds(true)
		}
		return true
	}
	return false
}

func (a *App) filterBySavedLibraryKind(notes []*noteInfo, pinned int) ([]*noteInfo, int) {
	s := &a.homeUI.fileKinds
	if !tabletHomePenPreview || s.filter == libraryKindUnknown {
		return notes, pinned
	}
	var found []*noteInfo
	pins := 0
	for i, n := range notes {
		if d, ok := s.cached[n.path]; ok && d.mod.Equal(n.mod) && d.kind == s.filter {
			found = append(found, n)
			if i < pinned {
				pins++
			}
		}
	}
	return found, pins
}

func (a *App) scanLibraryKinds(force bool) {
	h := &a.homeUI
	s := &h.fileKinds
	const fileLimit = 160
	roots := a.cfg.Dir()
	type entry struct {
		path    string
		version time.Time
	}
	files := make([]entry, 0, min(len(h.all), fileLimit))
	limited := false
	for _, n := range h.all {
		if kept, ok := s.cached[n.path]; !force && ok && kept.mod.Equal(n.mod) && kept.kind != libraryKindUnknown {
			continue
		}
		if len(files) == fileLimit {
			limited = true
			break
		}
		files = append(files, entry{n.path, n.mod})
	}
	if len(files) == 0 {
		s.partial = limited
		return
	}
	if force || s.cached == nil {
		s.cached = map[string]savedLibraryKind{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s.ctx, s.cancel, s.busy, s.partial = ctx, cancel, true, false
	a.async(func() func() {
		remainingPages := 480
		cache := make(map[string]savedLibraryKind, len(files))
		root, err := filepath.EvalSymlinks(roots)
		if err == nil {
			for _, n := range files {
				if ctx.Err() != nil {
					limited = true
					break
				}
				p, err := filepath.EvalSymlinks(n.path)
				if err != nil || !libraryUnder(root, p) {
					limited = true
					continue
				}
				info, err := os.Stat(p)
				if err != nil || !info.Mode().IsRegular() || !info.ModTime().Equal(n.version) {
					limited = true
					continue
				}
				kind := libraryKindUnknown
				if strings.EqualFold(filepath.Ext(p), ".pdf") {
					if remainingPages > 0 && info.Size() <= 32<<20 {
						marked, done, used := pdf.LibraryAnnotationStatus(ctx, p, min(remainingPages, 200))
						remainingPages -= used
						if marked {
							kind = libraryKindPDFNotes
						} else if done {
							kind = libraryKindPlainPDF
						}
					}
				} else {
					kind = savedNotebookKind(ctx, p)
				}
				if kind == libraryKindUnknown {
					limited = true
				}
				cache[n.path] = savedLibraryKind{n.version, kind}
			}
		} else {
			limited = true
		}
		cancel()
		return func() {
			if s.ctx != ctx {
				return
			}
			s.busy, s.partial, s.cancel, s.ctx = false, limited, nil, nil
			for path, r := range cache {
				// Cap the in-memory cache even when users revisit a changed Library.
				if len(s.cached) >= 900 {
					break
				}
				s.cached[path] = r
			}
		}
	})
}

func (a *App) tabletLibraryKindBar(gtx C) D {
	s := &a.homeUI.fileKinds
	w := min(gtx.Constraints.Max.X, gtx.Dp(465))
	if w <= 0 {
		return D{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(g C) D {
			g.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, g.Constraints.Max.Y)}
			var cols []layout.FlexChild
			for i, b := range libraryKindOptionsForHome {
				c := &s.buttons[i]
				cols = append(cols, layout.Flexed(1, func(g C) D {
					return c.Layout(g, func(g C) D {
						on := s.filter == b.kind
						semantic.Button.Add(g.Ops)
						semantic.DescriptionOp(b.label).Add(g.Ops)
						semantic.SelectedOp(on).Add(g.Ops)
						r := image.Rect(0, 0, g.Constraints.Max.X, g.Dp(34))
						fill, tint := cardBG, cMuted
						if on {
							fill, tint = markBG, cText
						} else if c.Hovered() {
							fill = cardHover
						}
						paint.FillShape(g.Ops, fill, clip.UniformRRect(r.Inset(g.Dp(1)), g.Dp(7)).Op(g.Ops))
						g.Constraints = layout.Exact(r.Max)
						return layout.Center.Layout(g, func(g C) D {
							l := material.Body2(a.th, b.short)
							l.Color, l.TextSize, l.MaxLines = tint, unit.Sp(12), 1
							return l.Layout(g)
						})
					})
				}))
			}
			return layout.Flex{}.Layout(g, cols...)
		}),
		layout.Rigid(func(g C) D {
			if s.filter == libraryKindUnknown {
				return D{}
			}
			if s.busy {
				return a.text(g, "Checking saved file types…", cMuted, 11)
			}
			label := ""
			if s.partial {
				label = "Partial results · Some files could not be verified."
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(g,
				layout.Flexed(1, func(g C) D { return a.text(g, label, cMuted, 11) }),
				layout.Rigid(func(g C) D { return a.flatButton(g, &s.refresh, gSearch, "Check again", false) }))
		}))
}
