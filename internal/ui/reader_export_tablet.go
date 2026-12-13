//go:build (android && dottablet) || tabletpreview

package ui

import (
	"dot/internal/document"
	"dot/internal/settings"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

const readerMenuV2 = true

const (
	readerFormatPDF = iota
	readerFormatPNG
	readerFormatMarkdown
	readerFormatHTML
	readerFormatPNGZip
	readerFormatCount
)

var readerFormats = [readerFormatCount]struct{ name, detail string }{
	{"PDF", "Annotations and layout"},
	{"PNG", "Current page"},
	{"Markdown", "Typed text only"},
	{"HTML", "Typed text only"},
	{"PNG ZIP", "All pages as numbered images"},
}

type readerExportState struct {
	transcriptOpen, transcriptSave, transcriptCancel widget.Clickable
	transcriptField                                  widget.Editor
	transcriptPage                                   *document.Page

	entry, back, all, favs, search widget.Clickable
	selectFormat, star             [readerFormatCount]widget.Clickable
	open, headerActions            bool
	pngZipBusy                     bool
}

var readerFullStar = iconGlyph(icons.ToggleStar)

func (a *App) readerMenuV2Active() bool { return !a.home }
func (a *App) readerExportOpen() bool   { return a.showMenu && a.readerExportUI.open && !a.home }
func (a *App) readerCloseExportChooser() {
	if a.readerExportUI.open {
		a.menuList.Position = layout.Position{}
	}
	a.readerExportUI.open = false
}
func (a *App) readerHeaderAvailable() bool         { return a.readerExportUI.headerActions }
func (a *App) readerSetHeaderAvailable(value bool) { a.readerExportUI.headerActions = value }

func (a *App) readerMenuClicks(gtx C) {
	s := &a.readerExportUI
	if !a.showMenu || a.home {
		s.transcriptPage = nil
		a.readerCloseExportChooser()
	}
	if !a.home && s.search.Clicked(gtx) {
		a.openPalette()
	}
	if a.showMenu && !a.home && s.entry.Clicked(gtx) {
		s.open = true
		a.menuList.Position = layout.Position{}
	}
}

func (a *App) readerSearchControl(gtx C, top bool) D {
	if top {
		return a.iconBtnFeedback(gtx, &a.readerExportUI.search, gSearch, a.paletteUI.on, "Search", false)
	}
	return a.menuRow(gtx, &a.readerExportUI.search, gSearch, "Search", "")
}

func (a *App) readerThemeControl(gtx C, top bool) D {
	g, label := gMoon, "Switch to dark theme"
	if !lightTheme {
		g, label = gSun, "Switch to light theme"
	}
	if top {
		return a.iconBtnFeedback(gtx, &a.themeBtn, g, false, label, false)
	}
	return a.menuRow(gtx, &a.themeBtn, g, label, "")
}

func (a *App) readerExportEntry(gtx C) D {
	s := &a.readerExportUI
	if s.transcriptOpen.Clicked(gtx) {
		i := a.cv.Current()
		if i >= 0 && i < len(a.doc.Pages) {
			s.transcriptPage = a.doc.Pages[i]
			s.transcriptField = widget.Editor{MaxLen: document.ReviewedTranscriptLimit}
			s.transcriptField.SetText(s.transcriptPage.ReviewedTranscript)
			gtx.Execute(key.FocusCmd{Tag: &s.transcriptField})
		}
	}
	if s.transcriptCancel.Clicked(gtx) {
		s.transcriptPage = nil
	}
	if s.transcriptSave.Clicked(gtx) && s.transcriptPage != nil {
		for _, p := range a.doc.Pages {
			if p == s.transcriptPage {
				a.doc.SetReviewedTranscript(p, s.transcriptField.Text())
				a.notify("Page transcript updated")
				break
			}
		}
		s.transcriptPage = nil
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return a.menuRow(gtx, &s.entry, gExport, "Export…", "") }),
		layout.Rigid(func(gtx C) D { return a.menuRow(gtx, &s.transcriptOpen, gSearch, "Page transcript (manual)", "") }),
		layout.Rigid(func(gtx C) D {
			if s.transcriptPage == nil {
				return D{}
			}
			return layout.UniformInset(12).Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(material.Body2(a.th, "Type a searchable transcript. Dot does not read your ink automatically.").Layout),
					layout.Rigid(func(gtx C) D {
						gtx.Constraints.Min.Y = gtx.Dp(72)
						gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(112))
						return material.Editor(a.th, &s.transcriptField, "Page transcript").Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D { return a.menuRow(gtx, &s.transcriptSave, gRename, "Save transcript", "") }),
					layout.Rigid(func(gtx C) D { return a.menuRow(gtx, &s.transcriptCancel, gBack, "Cancel", "") }),
				)
			})
		}),
	)
}

func readerVisibleFormats(stars uint8, only bool) []int {
	out := make([]int, 0, readerFormatCount)
	for i := range readerFormats {
		if !only || stars&(1<<i) != 0 {
			out = append(out, i)
		}
	}
	return out
}

func (a *App) saveReaderFormats(stars uint8, only bool) {
	a.cfg.ReaderExportStars, a.cfg.ReaderExportFavorites = stars, only
	owner := a
	if a.backupParent != nil {
		owner = a.backupParent
	}
	owner.cfg.ReaderExportStars, owner.cfg.ReaderExportFavorites = stars, only
	if owner.pane != nil {
		owner.pane.cfg.ReaderExportStars, owner.pane.cfg.ReaderExportFavorites = stars, only
	}
	if err := settings.Save(owner.collectSettings()); err != nil {
		a.notify("Couldn’t remember export preferences")
	}
}

func (a *App) chooseReaderExport(format int) {
	a.showMenu = false
	a.readerCloseExportChooser()
	switch format {
	case readerFormatPDF:
		a.exportPDF()
	case readerFormatPNG:
		a.exportPNG()
	case readerFormatPNGZip:
		a.exportReaderPNGZip()
	case readerFormatMarkdown:
		a.exportTypedNotes(".md")
	case readerFormatHTML:
		a.exportTypedNotes(".html")
	}
}

func (a *App) readerExportChooser(gtx C) D {
	s := &a.readerExportUI
	if s.back.Clicked(gtx) {
		s.open = false
		a.menuList.Position = layout.Position{}
		return D{}
	}
	stars, only := a.cfg.ReaderExportStars, a.cfg.ReaderExportFavorites
	if s.all.Clicked(gtx) {
		only = false
	}
	if s.favs.Clicked(gtx) {
		only = true
	}
	// Only currently visible controls may ever change the saved preference.
	for _, i := range readerVisibleFormats(a.cfg.ReaderExportStars, a.cfg.ReaderExportFavorites) {
		if s.star[i].Clicked(gtx) {
			stars ^= 1 << i
		}
		if s.selectFormat[i].Clicked(gtx) {
			a.chooseReaderExport(i)
			return D{}
		}
	}
	if stars != a.cfg.ReaderExportStars || only != a.cfg.ReaderExportFavorites {
		a.saveReaderFormats(stars, only)
		a.menuList.Position = layout.Position{}
	}
	return card(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		header := layout.Rigid(func(g C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(g,
				layout.Rigid(func(g C) D { return a.iconBtnFeedback(g, &s.back, gUndo, false, "Back to reader actions", false) }),
				layout.Rigid(func(g C) D { return a.title(g, "EXPORT FORMAT") }),
			)
		})
		filters := layout.Rigid(func(g C) D {
			return layout.Inset{Top: 4, Bottom: 6}.Layout(g, func(g C) D {
				return segmented(g, a, []segment{{&s.all, "All formats", !only}, {&s.favs, "Favorites", only}})
			})
		})
		choices := readerVisibleFormats(stars, only)
		footer := layout.Rigid(func(g C) D { return a.text(g, "Star formats to keep them in Favorites.", cMuted, 12) })
		if len(choices) == 0 {
			footer = layout.Rigid(func(g C) D { return a.text(g, "No favorites yet. Go to All formats to star one.", cMuted, 12) })
		}
		list := func(g C) D {
			a.menuList.Axis = layout.Vertical
			return material.List(a.th, &a.menuList).Layout(g, len(choices), func(g C, idx int) D {
				i := choices[idx]
				f := readerFormats[i]
				t := gStar
				active := stars&(1<<i) != 0
				label := "Star " + f.name
				if active {
					t, label = readerFullStar, "Unstar "+f.name
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(g,
					layout.Flexed(1, func(g C) D {
						return s.selectFormat[i].Layout(g, func(g C) D {
							semantic.DescriptionOp("Export " + f.name).Add(g.Ops)
							return layout.Inset{Top: 6, Bottom: 6, Left: 9}.Layout(g, func(g C) D {
								return layout.Flex{Axis: layout.Vertical}.Layout(g,
									layout.Rigid(func(g C) D { return a.text(g, f.name, cText, 15) }),
									layout.Rigid(func(g C) D { return a.text(g, f.detail, cMuted, 11) }),
								)
							})
						})
					}),
					layout.Rigid(func(g C) D { return a.iconBtnFeedback(g, &s.star[i], t, active, label, false) }),
				)
			})
		}
		// Reserve the footer on short portrait or split readers. The choices
		// scroll within the available height independently of the header.
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, header, filters,
			layout.Flexed(1, func(g C) D {
				g.Constraints.Min.Y = 0
				g.Constraints.Max.Y = max(0, min(g.Constraints.Max.Y, g.Dp(240)))
				return list(g)
			}), footer)
	})
}
