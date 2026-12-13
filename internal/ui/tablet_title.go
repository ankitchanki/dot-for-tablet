//go:build (android && dottablet) || tabletpreview

package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"dot/internal/marks"
	"dot/internal/settings"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type tabletTitleState struct {
	button, save, cancel widget.Clickable
	editor               widget.Editor
	open, focus          bool
	path, problem        string
	kindPath, kind       string
}

func (a *App) tabletDocumentKind() string {
	ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(a.path), "."))
	if len(a.doc.Pages) > 0 && a.doc.Pages[0].Background.Type == "pdf" {
		return "PDF"
	}
	if ext == "DOTT" || ext == "XOPP" || ext == "INK" {
		st := &a.tabletTitleUI
		if st.kindPath != a.path {
			st.kindPath, st.kind = a.path, marks.Of(a.path).SourceKind
		}
		if st.kind != "" {
			return st.kind
		}
	}
	switch ext {
	case "DOTT", "XOPP", "INK", "PDF", "MD", "TXT":
		return ext
	}
	return "NOTE"
}

func (a *App) tabletTitle(gtx C) D {
	if a.home || a.pageNotesParent != nil || gtx.Constraints.Max.X < gtx.Dp(72) {
		return D{}
	}
	s := &a.tabletTitleUI
	if s.button.Clicked(gtx) && a.path != "" && !s.open && a.loading == "" {
		s.path, s.problem, s.open, s.focus = a.path, "", true, true
		s.editor.SingleLine, s.editor.Submit = true, true
		n := a.baseName()
		s.editor.SetText(n)
		s.editor.SetCaret(0, len([]rune(n)))
		gtx.Execute(op.InvalidateCmd{})
	}
	return s.button.Layout(gtx, func(g C) D {
		if a.path != "" {
			semantic.DescriptionOp("Rename " + a.baseName()).Add(g.Ops)
		}
		return layout.Inset{Left: 7, Right: 7, Top: 7, Bottom: 7}.Layout(g, func(g C) D {
			badge := func(g C) D {
				m := op.Record(g.Ops)
				d := layout.Inset{Left: 5, Right: 5, Top: 2, Bottom: 2}.Layout(g, func(g C) D { return a.text(g, a.tabletDocumentKind(), cAccent, 11) })
				call := m.Stop()
				paint.FillShape(g.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: d.Size}, g.Dp(5)).Op(g.Ops))
				call.Add(g.Ops)
				return d
			}
			b := recordWidget(g, badge)
			// The type stays legible even when a long title must truncate.
			g.Constraints.Max.X = min(g.Constraints.Max.X, g.Dp(230))
			return layout.Flex{Alignment: layout.Middle}.Layout(g,
				layout.Rigid(func(g C) D {
					g.Constraints.Min.X = 0
					g.Constraints.Max.X = max(0, g.Constraints.Max.X-b.dims.Size.X)
					label := material.Body2(a.th, a.baseName())
					label.Color, label.MaxLines = cText, 1
					return layout.Inset{Right: 5}.Layout(g, func(g C) D {
						if !a.readerChrome.titlePageCount || a.doc == nil || len(a.doc.Pages) == 0 {
							return label.Layout(g)
						}
						label.Font.Weight = font.SemiBold
						return layout.Flex{Axis: layout.Vertical}.Layout(g,
							layout.Rigid(label.Layout),
							layout.Rigid(func(g C) D {
								return a.text(g, fmt.Sprintf("Page %d of %d", a.cv.Current()+1, len(a.doc.Pages)), cMuted, 11)
							}))
					})
				}),
				layout.Rigid(func(g C) D { b.call.Add(g.Ops); return b.dims }),
			)
		})
	})
}

func (a *App) tabletTitleDialog(gtx C) {
	s := &a.tabletTitleUI
	if !s.open || a.home {
		return
	}
	if s.path != a.path {
		s.open = false
		return
	}
	if s.cancel.Clicked(gtx) {
		gtx.Execute(key.SoftKeyboardCmd{Show: false})
		s.open = false
		return
	}
	if s.focus {
		gtx.Execute(key.FocusCmd{Tag: &s.editor})
		gtx.Execute(key.SoftKeyboardCmd{Show: true})
		s.focus = false
	}
	save := s.save.Clicked(gtx)
	for {
		e, ok := s.editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			save = true
		}
	}
	if save {
		if err := a.renameTabletDocument(s.path, s.editor.Text()); err != nil {
			s.problem = err.Error()
		} else {
			gtx.Execute(key.SoftKeyboardCmd{Show: false})
			s.open = false
			return
		}
	}
	paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0)
	at(gtx, layout.Center, layout.Inset{Left: 12, Right: 12}, func(g C) D {
		g.Constraints.Max.X = min(g.Constraints.Max.X, g.Dp(380))
		g.Constraints.Min = image.Point{}
		return card(g, func(g C) D {
			g.Constraints.Min.X = g.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(g,
				layout.Rigid(func(g C) D { return a.text(g, "Rename in Dot", cText, 17) }),
				layout.Rigid(func(g C) D {
					return layout.Inset{Top: 8, Bottom: 8}.Layout(g, func(g C) D {
						ed := material.Editor(a.th, &s.editor, "Document name")
						ed.Color, ed.HintColor = cText, cMuted
						return ed.Layout(g)
					})
				}),
				layout.Rigid(func(g C) D {
					if s.problem != "" {
						return a.text(g, s.problem, cDanger, 12)
					}
					return a.text(g, "This won’t rename your original download.", cMuted, 12)
				}),
				layout.Rigid(func(g C) D {
					return layout.Inset{Top: 12}.Layout(g, func(g C) D {
						return layout.Flex{Spacing: layout.SpaceEnd}.Layout(g,
							layout.Rigid(func(g C) D { return a.chip(g, &s.cancel, "Cancel", false) }),
							layout.Rigid(func(g C) D { return a.chip(g, &s.save, "Rename", true) }))
					})
				}),
			)
		})
	})
}

func renamedTabletPath(src, name string) (string, error) {
	ext := filepath.Ext(src)
	name = strings.TrimSpace(name)
	if strings.EqualFold(filepath.Ext(name), ext) {
		name = strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
	}
	if name == "" || name == "." || name == ".." || len(name+ext) > 240 || strings.ContainsAny(name, `/\:*?"<>|`) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", errors.New("Choose a short name without special characters")
	}
	return filepath.Join(filepath.Dir(src), name+ext), nil
}

func renameTabletCopy(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("The saved copy is not available")
	}
	if src == dst {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(src))
	switch ext {
	case ".dott", ".xopp", ".ink", ".html", ".htm", ".xhtml":
	default:
		return errors.New("Only saved Dot copies can be renamed")
	}
	side := false
	// An Xournal attachment is a real sibling, not the user's source file.
	if ext == ".xopp" {
		if inf, err := os.Lstat(src + ".bg.pdf"); err == nil {
			if !inf.Mode().IsRegular() {
				return errors.New("The notebook attachment cannot be moved safely")
			}
			if err = moveTabletNoReplace(src+".bg.pdf", dst+".bg.pdf"); err != nil {
				return renameTabletMoveError(err)
			}
			side = true
		} else if !os.IsNotExist(err) {
			return errors.New("The notebook attachment could not be checked")
		}
	}
	if err = moveTabletNoReplace(src, dst); err != nil {
		if side {
			if back := moveTabletNoReplace(dst+".bg.pdf", src+".bg.pdf"); back != nil {
				return errors.New("Could not restore the attachment name; both files are still on disk")
			}
		}
		return renameTabletMoveError(err)
	}
	return nil
}

var errRenameTabletTaken = errors.New("That name is already in use")

func renameTabletMoveError(err error) error {
	if errors.Is(err, os.ErrExist) {
		return errRenameTabletTaken
	}
	return errors.New("Could not move the saved copy")
}

func (a *App) renameTabletDocument(src, name string) error {
	if src == "" || a.path != src || a.loading != "" || len(a.saving) > 0 || a.homeUI.saving {
		return errors.New("Wait for this document to finish saving")
	}
	peer := a.pane
	if a.backupParent != nil {
		peer = a.backupParent
	}
	if peer != nil && (peer.path == src || peer.saving[filepath.Clean(src)]) {
		return errors.New("Close this copy in the other pane first")
	}
	relative, err := filepath.Rel(a.cfg.Dir(), src)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("Only your saved copy in Dot can be renamed here")
	}
	dst, err := renamedTabletPath(src, name)
	if err != nil {
		return err
	}
	if dst == src {
		return nil
	}
	if !a.rememberPDF(nil) {
		return errors.New("Could not save the PDF reading position")
	}
	if err = renameTabletCopy(src, dst); err != nil {
		return err
	}
	a.applyTabletRename(src, dst)
	// Keep an active Xournal page pointing at the relocated companion.
	for _, p := range a.doc.Pages {
		if p.Background.PDFPath == src+".bg.pdf" {
			p.Background.PDFPath = dst + ".bg.pdf"
		}
	}
	return nil
}

func (a *App) applyTabletRename(src, dst string) {
	a.marked(marks.Rename(src, dst))
	owner := a
	if a.backupParent != nil {
		owner = a.backupParent
	}
	update := func(p *App) {
		if n := p.homeUI.cache[src]; n != nil {
			delete(p.homeUI.cache, src)
			n.path, n.name = dst, strings.TrimSuffix(filepath.Base(dst), filepath.Ext(dst))
			p.homeUI.cache[dst] = n
		}
		if p.path == src {
			p.path = dst
		}
		for i, r := range p.cfg.Recent {
			if r == src {
				p.cfg.Recent[i] = dst
			}
		}
	}
	update(owner)
	if owner.pane != nil {
		update(owner.pane)
	}
	if a != owner && owner.pane != a {
		update(a)
	}
	if err := settings.Save(owner.collectSettings()); err != nil {
		a.notify("Renamed, but could not update Recents")
	}
}

func (a *App) tabletTitleFallback(compact bool) layout.Widget {
	return func(gtx C) D {
		// When the compact toolbar omits the title in a narrow or split pane,
		// give it a small persistent home beside the bottom-left corner controls.
		if compact && !a.inSplit && gtx.Constraints.Max.X >= gtx.Dp(330) {
			return D{}
		}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(160))
		if a.path == "" || gtx.Constraints.Max.X < gtx.Dp(72) || a.pageNotesParent != nil {
			return D{}
		}
		return pill(gtx, a.tabletTitle)
	}
}

func (a *App) tabletRenameOpen() bool { return a.tabletTitleUI.open }
func (a *App) tabletRenameClose()     { a.tabletTitleUI.open = false }

// The HTML WebView uses a native dialog; deliver completed filesystem
// renames back to the Go UI without blocking either UI thread.
var htmlRenameQueue = struct {
	admit  chan struct{}
	result chan [2]string
}{make(chan struct{}, 4), make(chan [2]string, 4)}

func (a *App) drainTabletHTMLRenames() {
	for {
		select {
		case r := <-htmlRenameQueue.result:
			a.applyTabletRename(r[0], r[1])
			<-htmlRenameQueue.admit
		default:
			return
		}
	}
}
