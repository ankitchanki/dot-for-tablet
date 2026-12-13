//go:build android || tabletpreview

package ui

import (
	"image"
	"time"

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
	readerTips [6]readerPenTip
	split      penDockSplit
	enabled    widget.Bool
	play       widget.Clickable
	guide      bool
	penDockGuideState
	collapsed                        bool
	buttons, overflow                [dockActionCount]widget.Clickable
	topTools                         bool
	topToolMask                      uint32
	fullTools                        bool
	navSettings, navTools, hideTools widget.Clickable
	follow, writingOpt               widget.Bool
	writing                          penDockWritingTray
	followState                      penDockFollow
	drag                             penDockDrag
	wheel                            penDockWheel
	gripRect, railRect               image.Rectangle
	fadeAt                           time.Time
	fadeWriting                      bool
}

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
	if p.writingOpt.Update(gtx) {
		a.cfg.PenDockWritingTray = p.writingOpt.Value
		for _, other := range []*App{a, a.penDock.split.peer, a.pane, a.pageNotesParent} {
			if other != nil {
				other.cfg.PenDockWritingTray = a.cfg.PenDockWritingTray
				other.syncPenDockWritingTray()
			}
		}
		if err := settings.Save(a.collectSettings()); err != nil {
			a.notify("Couldn't save Floating writing tools preference.")
		}
	} else {
		p.writingOpt.Value = a.cfg.PenDockWritingTray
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
		a.syncPenDockWritingTray()
		if peer := p.split.peer; peer != nil {
			peer.syncPenDockWritingTray()
		}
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
		if a.penDock.writing.visible && e.State == key.Press && e.Name == key.NameEscape {
			a.penDock.writing.dismiss()
			return true
		}
		if a.penDock.wheel.open && e.State == key.Press && e.Name == key.NameEscape {
			a.penDock.wheel.back()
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
		!a.showMenu && !a.showStyle && !a.showSetup &&
		!a.showHelp && !a.settingsUI.over && !a.penDock.guide &&
		!a.tourUI.on && !a.paletteUI.on && !a.stickerUI.on && !a.exportUI.on &&
		!a.linkUI.on && !a.findUI.on && !a.pdfSticky.show && !a.cv.ZoomWindowOn() && !a.cv.HasSelection() &&
		!a.cv.Picking() && (!a.typing(gtx) || a.penDockTyping(gtx))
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
	dockLasso
	dockShape
	dockText
	dockArrow
	dockFill
	dockLaser
	dockPan
	dockActionCount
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
			if t == canvas.Pen {
				a.penDockToggleWheel(false)
			}
		}
	case dockArrow:
		a.penDock.wheel.open = false
		if a.cv.Tool == canvas.Select && a.arrowSel {
			a.showStyle = !a.showStyle
		} else {
			a.pickArrow()
		}
	case dockLasso, dockShape, dockText, dockFill, dockLaser, dockPan:
		a.penDock.wheel.open = false
		t, _ := dockDrawingTool(i)
		if a.toolActive(t) {
			a.showStyle = !a.showStyle
		} else {
			a.cv.SetTool(t)
			a.arrowSel, a.cv.SelectBox = false, false
			a.showStyle = t == canvas.Shape || t == canvas.Fill
		}
	case dockUndo:
		a.undo()
	case dockRedo:
		a.redo()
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

func (a *App) penDockRailRect() image.Rectangle { return a.penDock.railRect.Union(a.penDock.gripRect) }

func (a *App) penDockView(gtx C) {
	a.penDockIn(gtx, 76, a.inSplit && a.isPane)
}

func (a *App) penDockIn(gtx C, margin unit.Dp, right bool) {
	p := &a.penDock
	// Compute for the full pane even while the reader's More menu is
	// open. It lists only tools that did not fit in a top-docked rail.
	baseAxis, baseArea := penDockBoundsFor(gtx, margin, a.penDockSlots())
	canTop := penDockTopFits(gtx, baseArea, dockTopCoreCount)
	p.topTools = canTop && a.penDockEdge(right) == "top"
	var actions [dockActionCount]int
	var count int
	fill := func() {
		p.topToolMask = 0
		switch {
		case p.topTools:
			n := max(0, (baseArea.Dx()-2*gtx.Dp(6))/scaled(gtx, 44.0/36).Dp(36))
			count = a.penDockTopActions(&actions, n)
			for _, id := range actions[:count] {
				p.topToolMask |= 1 << id
			}
		default:
			actions = [dockActionCount]int{dockPen, dockHighlight, dockErase, dockUndo, dockRedo, dockHide}
			count = 6
			if a.cv.CanAddPDFSticky() {
				actions[count] = dockSticky
				count++
			}

		}
		if p.collapsed {
			actions[0], count = dockShow, 1
		}
	}
	fill()
	if !a.penDockAvailable(gtx) || baseArea.Empty() {
		p.writing.reset()
		p.wheel.open = false
		p.drag = penDockDrag{}
		p.railRect, p.gripRect = image.Rectangle{}, image.Rectangle{}
		return
	}
	axis, area := baseAxis, baseArea
	if p.topTools {
		axis = layout.Horizontal
		if p.fullTools {
			p.fullTools = false
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	for _, i := range actions[:count] {
		if p.buttons[i].Clicked(gtx) {
			a.penDockActivate(gtx, i)
			gtx.Execute(op.InvalidateCmd{})
			if a.showStyle {
				return
			}
			break
		}
	}
	if a.layoutPenDockWritingTray(gtx, axis, actions[:count]) {
		return
	}
	// Expansion or collapse may change the set of controls mid-frame.
	fill()
	hoverIndex := -1
	g := gtx
	g.Constraints = layout.Constraints{Max: area.Size()}
	bar := recordWidget(g, func(gtx C) D {
		return layout.Inset{Top: 4, Bottom: 4, Left: 5, Right: 5}.Layout(gtx, func(gtx C) D {
			var parts [dockActionCount]layout.FlexChild
			for n, i := range actions[:count] {
				parts[n] = layout.Rigid(func(gtx C) D {
					t, ok := dockDrawingTool(i)
					active := ok && a.toolActive(t) || i == dockArrow && a.cv.Tool == canvas.Select && a.arrowSel
					btn := &p.buttons[i]
					dims := a.iconBtnFeedbackWithTip(scaled(gtx, 44.0/36), btn, penDockGlyphs[i], active, penDockLabels[i], false, false)
					if btn.Hovered() && !btn.Pressed() {
						hoverIndex = n
					}
					return dims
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
	penDockSnapGuides(gtx, area, p.drag, canTop)
	if axis == layout.Vertical {
		a.penDockWheelView(gtx, rect, rightEdge)
	}
	corner := gtx.Dp(14)
	r := clip.RRect{Rect: rect, SE: corner}
	if axis == layout.Horizontal {
		r = clip.UniformRRect(rect, corner)
	} else if rightEdge {
		r = clip.RRect{Rect: rect, SW: corner}
	}
	if p.collapsed {
		if rightEdge {
			r.NW = corner
		} else {
			r.NE = corner
		}
	}
	// Fade only the edge rail during actual stylus handwriting, not the menus.
	opacity := a.penDockWritingOpacity(gtx, axis == layout.Vertical && a.cv.StylusWritingActive())
	dim := paint.PushOpacity(gtx.Ops, opacity)
	paint.FillShape(gtx.Ops, cSurface, r.Op(gtx.Ops))
	block(gtx, rect, 0)
	a.penDockGrip(gtx, axis, rect, area, canTop)
	{
		t := op.Offset(pos).Push(gtx.Ops)
		bar.call.Add(gtx.Ops)
		t.Pop()
	}
	dim.Pop()
	if axis == layout.Horizontal {
		// In a short pane the wheel and horizontal rail may intersect.
		// Give visible arc controls priority over the rail underneath.
		a.penDockWheelView(gtx, rect, rightEdge)
	}
	if p.wheel.open && p.wheel.picker != nil {
		a.dockColorPicker(gtx, &p.wheel)
	}
	if hoverIndex >= 0 && !p.drag.down && !p.wheel.open && !a.showPages && opacity > .95 {
		offset := image.Pt(gtx.Dp(5), gtx.Dp(4))
		cell := scaled(gtx, 44.0/36).Dp(36)
		if axis == layout.Horizontal {
			offset.X += hoverIndex * cell
		} else {
			offset.Y += hoverIndex * cell
		}
		a.drawPenDockTooltip(gtx, rect.Min.Add(offset), cell, axis, rightEdge, penDockTipLabel(actions[hoverIndex]))
	}
	a.diagnosticPenDockDraw(p.collapsed)
}

func (a *App) penDockSlots() int {
	count := 6
	if a.cv.CanAddPDFSticky() {
		count++
	}
	return count
}

func (a *App) penDockWritingOpacity(g C, writing bool) float32 {
	p := &a.penDock
	if writing != p.fadeWriting {
		p.fadeWriting, p.fadeAt = writing, g.Now
	}
	const fadeFor = 115 * time.Millisecond
	if writing {
		return .28
	}
	if p.fadeAt.IsZero() || motionOff || !g.Now.Before(p.fadeAt.Add(fadeFor)) {
		return 1
	}
	g.Execute(op.InvalidateCmd{})
	return .28 + .72*float32(ease(float64(g.Now.Sub(p.fadeAt))/float64(fadeFor)))
}
