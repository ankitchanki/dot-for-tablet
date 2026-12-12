//go:build android || tabletpreview

package ui

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/canvas"
	"dot/internal/settings"
)

// The dock belongs to the current notebook pane: it never crosses into
// another app, maps screen coordinates or requires accessibility access.
type penDockState struct {
	split   penDockSplit
	enabled widget.Bool
	play    widget.Clickable
	guide   bool
	penDockGuideState
	collapsed                        bool
	buttons                          [9]widget.Clickable
	circlet                          widget.Bool
	fullTools                        bool
	navSettings, navTools, hideTools widget.Clickable
	follow                           widget.Bool
	followState                      penDockFollow
	drag                             penDockDrag
	wheel                            penDockWheel
	gripRect, railRect               image.Rectangle
}

// A platform launcher, wired only in the Android tablet build. It reports
// whether Android accepted the handoff, not what Circlet subsequently opened.
var launchCirclet func() bool

var (
	penDockExpand  = iconGlyph(icons.NavigationMoreHoriz)
	penDockPreview = iconGlyph(icons.AVPlayArrow)
)

func init() {
	paletteSettings = append(paletteSettings, paletteSetting{
		"Writing", "PenDock", "", "pen dock floating toolbar stylus eraser highlighter undo redo preview",
	})
}

func (a *App) penDockControls(gtx C) D {
	p := &a.penDock

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &p.play, penDockPreview, "Preview", false) }),
		layout.Rigid(layout.Spacer{Width: 12}.Layout),
		layout.Rigid(func(gtx C) D { return a.onOff(gtx, &p.enabled, "PenDock") }),
	)
}

func (a *App) penDockSettingsClicks(gtx C) {
	p := &a.penDock
	if launchCirclet != nil && p.circlet.Update(gtx) {
		prior := a.cfg.PenDockCirclet
		a.cfg.PenDockCirclet = p.circlet.Value
		if err := settings.Save(a.collectSettings()); err != nil {
			a.cfg.PenDockCirclet, p.circlet.Value = prior, prior
			a.notify("Couldn't save the Circlet shortcut preference")
		} else {
			for _, other := range []*App{p.split.peer, a.pane, a.pageNotesParent} {
				if other != nil {
					other.cfg.PenDockCirclet = a.cfg.PenDockCirclet
				}
			}
		}
	} else {
		p.circlet.Value = a.cfg.PenDockCirclet
	}
	if p.follow.Update(gtx) {
		a.cfg.PenDockFollow = p.follow.Value
		p.followState = penDockFollow{}
		a.sharePenDockPlacement()
		if err := settings.Save(a.collectSettings()); err != nil {
			a.notify("Couldn't save Follow pen preference.")
		}
	} else {
		p.follow.Value = a.cfg.PenDockFollow
	}
	if p.enabled.Update(gtx) {
		a.cfg.PenDock = p.enabled.Value
		if peer := p.split.peer; peer != nil {
			peer.cfg.PenDock = a.cfg.PenDock
			peer.penDock.collapsed, peer.penDock.fullTools, peer.penDock.wheel.open = false, false, false
		}
		p.collapsed, p.fullTools, p.wheel.open = false, false, false
		err := settings.Save(a.collectSettings())
		kind := "pendock.off"
		if a.cfg.PenDock {
			kind = "pendock.on"
		}
		diagnosticPenDockEvent(kind, err != nil)
		if err != nil {
			a.notify("Couldn't save the PenDock preference")
		}
	} else {
		p.enabled.Value = a.cfg.PenDock
	}
	if p.play.Clicked(gtx) {
		diagnosticPenDockEvent("pendock.guide", false)
		p.guide = true
		p.penDockGuideState = penDockGuideState{}
	}
}

func (a *App) showPenDockGuide(gtx C) {
	if !a.penDock.guide {
		return
	}
	if a.home && !a.settingsUI.on || !a.home && !a.settingsUI.over {
		a.penDock.guide = false
		return
	}
	a.penDockGuide(gtx)
}

func (a *App) penDockKey(e key.Event) bool {
	if !a.penDock.guide {
		if a.penDock.wheel.open && e.State == key.Press && e.Name == key.NameEscape {
			a.penDock.wheel.open = false
			return true
		}
		return false
	}
	if e.State == key.Press && e.Name == key.NameEscape {
		a.penDock.guide = false
	}
	return true
}

// Keep the rail out of the tools' own panels and out of text editing.
// The left edge is free even on the compact tablet layout, which puts
// the other actions on the right.
func (a *App) penDockAvailable(gtx C) bool {
	return a.cfg.PenDock && !a.penDockInactive() && !a.home && a.loading == "" && !a.focus &&
		!a.showMenu && !a.showStyle && !a.showPages && !a.showSetup &&
		!a.showHelp && !a.settingsUI.over && !a.penDock.guide &&
		!a.tourUI.on && !a.paletteUI.on && !a.stickerUI.on && !a.exportUI.on &&
		!a.linkUI.on && !a.findUI.on && !a.pdfSticky.show && !a.cv.ZoomWindowOn() && !a.cv.HasSelection() &&
		!a.cv.Picking() && !a.typing(gtx)
}

const (
	dockPen = iota
	dockHighlight
	dockErase
	dockUndo
	dockRedo
	dockHide
	dockShow
	dockSticky
	dockCirclet
)

// Use dot's own pen choices, history and colour bar, not simulated taps.
func (a *App) penDockAction(i int) {
	switch i {
	case dockPen, dockHighlight, dockErase, dockUndo, dockRedo, dockHide, dockShow:
		diagnosticPenDockEvent([...]string{"pendock.pen", "pendock.highlight", "pendock.erase", "pendock.undo", "pendock.redo", "pendock.collapse", "pendock.expand"}[i], false)
	}
	switch i {
	case dockPen, dockHighlight, dockErase:
		t := [...]canvas.Tool{canvas.Pen, canvas.Highlighter, canvas.Eraser}[i]
		if a.toolActive(t) {
			if t == canvas.Pen || t == canvas.Highlighter {
				a.penDockToggleWheel(t == canvas.Highlighter)
			} else {
				a.penDock.wheel.open = false
				a.showStyle = true
				a.styleFull = false
			}
		} else {
			a.penDock.wheel.open = false
			a.cv.SetTool(t)
			a.arrowSel, a.cv.SelectBox = false, false
		}
	case dockUndo:
		a.undo()
	case dockRedo:
		a.redo()
	case dockCirclet:
		a.penDock.wheel.open = false
		if launchCirclet != nil && a.cfg.PenDockCirclet {
			ok := launchCirclet()
			diagnosticPenDockEvent("pendock.circlet.launch", !ok)
			if !ok {
				a.notify("Couldn't open Circlet. Check that Circlet Lite is installed and enabled.")
			}
		}
	case dockHide:
		a.penDock.wheel.open = false
		a.penDock.collapsed = true
	case dockShow:
		a.penDock.collapsed = false
	}
	if peer := a.penDock.split.peer; peer != nil && (i == dockShow || i == dockHide) {
		peer.penDock.collapsed = a.penDock.collapsed
	}
}

// At 110% (the smallest tablet scale), 44 units are 48 logical dp.
// In a short split pane, turn the rail sideways instead of clipping it.
func penDockPlacement(gtx C) (layout.Axis, image.Rectangle) {
	return penDockBounds(gtx, 76)
}

func penDockBounds(gtx C, margin unit.Dp) (layout.Axis, image.Rectangle) {
	return penDockBoundsFor(gtx, margin, 6)
}

func penDockBoundsFor(gtx C, margin unit.Dp, count int) (layout.Axis, image.Rectangle) {
	size := gtx.Constraints.Max
	cell := scaled(gtx, 44.0/36).Dp(36)
	m := 0
	axis := layout.Vertical
	area := image.Rectangle{Min: image.Pt(m, gtx.Dp(margin)), Max: image.Pt(size.X-m, size.Y-gtx.Dp(margin))}
	if area.Dy() < count*cell+2*gtx.Dp(4) {
		axis = layout.Horizontal
	}
	if area.Dy() < cell+2*gtx.Dp(4) || area.Dx() < cell+2*gtx.Dp(6) ||
		(axis == layout.Horizontal && area.Dx() < count*cell+2*gtx.Dp(6)) {
		return axis, image.Rectangle{}
	}
	return axis, area
}

func (a *App) penDockView(gtx C) {
	a.penDockIn(gtx, 76, a.inSplit && a.isPane)
}

func (a *App) penDockIn(gtx C, margin unit.Dp, right bool) {
	if !a.penDockAvailable(gtx) {
		a.penDock.wheel.open = false
		a.penDock.drag = penDockDrag{}
		a.penDock.railRect, a.penDock.gripRect = image.Rectangle{}, image.Rectangle{}
		return
	}
	p := &a.penDock
	var actions [8]int
	geometry := func() (layout.Axis, image.Rectangle, bool) {
		count := a.penDockSlots()
		axis, area := penDockBoundsFor(gtx, margin, count)
		add := a.penDockHasCirclet()
		if area.Empty() && add { // the optional slot must never hide the core tools
			axis, area = penDockBoundsFor(gtx, margin, count-1)
			add = false
		}
		return axis, area, add
	}
	fill := func(add bool) int {
		if p.collapsed {
			actions[0] = dockShow
			return 1
		}
		actions = [8]int{dockPen, dockHighlight, dockErase, dockUndo, dockRedo, dockHide}
		n := 6
		if a.cv.CanAddPDFSticky() {
			actions[n] = dockSticky
			n++
		}
		if add {
			actions[n] = dockCirclet
			n++
		}
		return n
	}
	axis, area, add := geometry()
	count := fill(add)
	if area.Empty() {
		return
	}
	for _, i := range actions[:count] {
		if p.buttons[i].Clicked(gtx) {
			if i == dockSticky {
				diagnosticPenDockEvent("pendock.sticky.add", false)
				a.startPDFSticky(gtx)
			} else {
				a.penDockAction(i)
			}
			gtx.Execute(op.InvalidateCmd{})
			if a.showStyle {
				return
			}
			break
		}
	}
	axis, area, add = geometry()
	count = fill(add)
	if area.Empty() {
		return
	}
	glyphs := [...]glyph{dockTipGlyph(a.cv.PenStyle, a.cv.PenColor), dockHighlighterGlyph(a.cv.HighlighterColor), gEraser, gUndo, gRedo, gMinus, penDockExpand, gPDFSticky, gSearch}
	labels := [...]string{"Pen", "Highlighter", "Eraser", "Undo", "Redo", "Collapse PenDock", "Open PenDock", "Add sticky note", "Circle to Search via Circlet"}
	g := gtx
	g.Constraints = layout.Constraints{Max: area.Size()}
	bar := recordWidget(g, func(gtx C) D {
		return layout.Inset{Top: 4, Bottom: 4, Left: 5, Right: 5}.Layout(gtx, func(gtx C) D {
			var parts [8]layout.FlexChild
			for n, i := range actions[:count] {
				parts[n] = layout.Rigid(func(gtx C) D {
					active := i <= dockErase && a.toolActive([...]canvas.Tool{canvas.Pen, canvas.Highlighter, canvas.Eraser}[i])
					return a.iconBtnFeedback(scaled(gtx, 44.0/36), &p.buttons[i], glyphs[i], active, labels[i], false)
				})
			}
			return layout.Flex{Axis: axis, Alignment: layout.Middle}.Layout(gtx, parts[:count]...)
		})
	})
	pos := a.penDockPosition(area, bar.dims.Size, axis, right)
	if axis == layout.Vertical && pos.Y < gtx.Dp(92) {
		pos.Y = min(area.Max.Y-bar.dims.Size.Y, gtx.Dp(92))
	}
	rect := image.Rectangle{Min: pos, Max: pos.Add(bar.dims.Size)}
	p.railRect = rect
	rightEdge := rect.Min.X+rect.Dx()/2 > gtx.Constraints.Max.X/2
	a.penDockWheelView(gtx, rect, rightEdge)
	corner := gtx.Dp(14)
	r := clip.RRect{Rect: rect, SE: corner}
	if rightEdge {
		r = clip.RRect{Rect: rect, SW: corner}
	}
	if p.collapsed {
		if rightEdge {
			r.NW = corner
		} else {
			r.NE = corner
		}
	}
	paint.FillShape(gtx.Ops, cSurface, r.Op(gtx.Ops))
	block(gtx, rect, 0)
	a.penDockGrip(gtx, axis, rect, area)
	{
		t := op.Offset(pos).Push(gtx.Ops)
		bar.call.Add(gtx.Ops)
		t.Pop()
	}
	a.diagnosticPenDockDraw(p.collapsed)
}

func (a *App) penDockHasCirclet() bool {
	return launchCirclet != nil && a.cfg.PenDockCirclet
}

func (a *App) penDockSlots() int {
	count := 6
	if a.cv.CanAddPDFSticky() {
		count++
	}
	if a.penDockHasCirclet() {
		count++
	}
	return count
}
