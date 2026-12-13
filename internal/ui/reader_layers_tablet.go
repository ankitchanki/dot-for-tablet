//go:build (android && dottablet) || tabletpreview

package ui

import (
	"dot/internal/document"
	"dot/internal/settings"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
	"image"
)

type tabletReaderChrome struct {
	display, layer, pages                      image.Rectangle // relative to header before placement
	layersState                                bool
	layerPage                                  *document.Page
	layerDoc                                   *document.Document
	layerBtn, layerDone, activeOnly, allLayers widget.Clickable
	layerList                                  widget.List
	titlePageCount                             bool
}

var readerLayersGlyph = iconGlyph(icons.MapsLayers)

func (a *App) readerLayersOpen() bool { return a.readerChrome.layersState }
func (a *App) closeReaderLayers()     { a.readerChrome.layersState = false }
func (a *App) readerLayerKey(g C, e key.Event) bool {
	if a.readerLayersOpen() && e.Name == key.NameEscape && e.State == key.Press {
		a.closeReaderLayers()
		return true
	}
	return false
}
func (a *App) readerLayerClick(g C) {
	s := &a.readerChrome
	if s.layerBtn.Clicked(g) && !a.cv.InputActive() && !a.home && a.doc != nil && len(a.doc.Pages) > 0 {
		s.layersState = !s.layersState
		if s.layersState {
			s.layerDoc, s.layerPage = a.doc, a.doc.Pages[a.cv.Current()]
			s.layerList.Position = layout.Position{}
			a.showMenu, a.showSetup, a.showStyle, a.showPages = false, false, false, false
			a.closeReaderDisplay()
		}
	}
}

func (a *App) readerLayersButton(g C, labelled bool) D {
	a.readerLayerClick(g)
	s := &a.readerChrome
	if labelled {
		return a.readerTileLabel(g, &s.layerBtn, readerLayersGlyph, "Layers", s.layersState)
	}
	return a.iconBtnFeedback(g, &s.layerBtn, readerLayersGlyph, s.layersState, "Layers", false)
}
func (a *App) readerLayersMenuEntry(g C) D {
	a.readerLayerClick(g)
	return a.menuRow(g, &a.readerChrome.layerBtn, readerLayersGlyph, "Layers", "")
}
func (a *App) setReaderEraserScope(allLayers bool) {
	root := a
	if a.pageNotesParent != nil {
		root = a.pageNotesParent
	} else if a.backupParent != nil {
		root = a.backupParent
	}
	for _, p := range []*App{root, root.pane} {
		if p == nil {
			continue
		}
		p.cfg.TabletEraseAllLayers = allLayers
		p.cv.EraseActiveLayerOnly = !allLayers
	}
	if err := settings.Save(root.collectSettings()); err != nil {
		a.notify("Couldn't save eraser scope.")
	}
}
func (a *App) readerLayersView(g C, anchor image.Rectangle) {
	s := &a.readerChrome
	if !s.layersState {
		return
	}
	if a.home || a.showMenu || a.showSetup || a.showPages || a.readerDisplayOpen() || a.settingsUI.over || a.pdfSticky.show ||
		a.doc == nil || a.doc != s.layerDoc || len(a.doc.Pages) == 0 || a.doc.Pages[a.cv.Current()] != s.layerPage {
		a.closeReaderLayers()
		return
	}
	if s.layerDone.Clicked(g) {
		a.closeReaderLayers()
		return
	}
	if s.activeOnly.Clicked(g) {
		a.setReaderEraserScope(false)
	}
	if s.allLayers.Clicked(g) {
		a.setReaderEraserScope(true)
	}
	vp := g.Constraints.Max
	w := min(g.Dp(295), vp.X-g.Dp(20))
	h := min(g.Dp(310), vp.Y-g.Dp(76))
	if w < g.Dp(160) || h < g.Dp(130) {
		a.closeReaderLayers()
		return
	}
	if anchor.Empty() {
		anchor = image.Rect(vp.X-g.Dp(45), 0, vp.X-g.Dp(9), g.Dp(54))
	}
	x := max(g.Dp(9), min(anchor.Max.X-w, vp.X-w-g.Dp(9)))
	y := max(g.Dp(51), anchor.Max.Y+g.Dp(8))
	h = min(h, vp.Y-y-g.Dp(9))
	if h < g.Dp(120) {
		a.closeReaderLayers()
		return
	}
	defer offset(g, x, y).Pop()
	defer clip.Rect{Max: image.Pt(w, h)}.Push(g.Ops).Pop()
	r := image.Rect(0, 0, w, h)
	refRect(g, r, g.Dp(13), refLight(0xfaf7f2, cSurface), refLight(0xe0d2c0, cBorder))
	block(g, r, g.Dp(13))
	g.Constraints = layout.Exact(r.Max)
	layout.Inset{Left: 10, Right: 10, Top: 5, Bottom: 9}.Layout(g, func(g C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(g,
			layout.Rigid(func(g C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(g,
					layout.Flexed(1, func(g C) D { return a.refLabel(g, "Layers", 16, true, cText) }),
					layout.Rigid(func(g C) D { return a.iconBtnFeedback(g, &s.layerDone, gClose, false, "Close layers", false) }))
			}),
			layout.Rigid(func(g C) D { return a.refLabel(g, "New marks go on the active layer", 11, false, cMuted) }),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			layout.Flexed(1, func(g C) D {
				rows := a.pageLayerRows(s.layerPage)
				s.layerList.Axis = layout.Vertical
				return a.scroll(&s.layerList).Layout(g, len(rows), func(g C, i int) D { return rows[i](g) })
			}),
			layout.Rigid(func(g C) D { return a.refLabel(g, "Eraser affects", 12, true, cText) }),
			layout.Rigid(func(g C) D {
				return layout.Flex{}.Layout(g,
					layout.Flexed(1, func(g C) D {
						return a.refButton(g, &s.activeOnly, nil, "Active layer", "Active layer", g.Constraints.Max.X, g.Dp(34), !a.cfg.TabletEraseAllLayers, true)
					}),
					layout.Rigid(layout.Spacer{Width: 4}.Layout),
					layout.Flexed(1, func(g C) D {
						return a.refButton(g, &s.allLayers, nil, "All visible", "All visible", g.Constraints.Max.X, g.Dp(34), a.cfg.TabletEraseAllLayers, true)
					}))

			}),
		)
	})
}
