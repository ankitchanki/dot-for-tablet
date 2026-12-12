//go:build android || tabletpreview

package ui

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/canvas"
	"dot/internal/settings"
)

// The dock belongs to the current notebook pane: it never crosses into
// another app, maps screen coordinates or requires accessibility access.
type penDockState struct {
	enabled widget.Bool
	play    widget.Clickable
	guide   bool
	penDockGuideState
	collapsed bool
	buttons   [7]widget.Clickable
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
	if p.enabled.Update(gtx) {
		a.cfg.PenDock = p.enabled.Value
		p.collapsed = false
		if err := settings.Save(a.collectSettings()); err != nil {
			a.notify("Couldn't save the PenDock preference")
		}
	} else {
		p.enabled.Value = a.cfg.PenDock
	}
	if p.play.Clicked(gtx) {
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
	return a.cfg.PenDock && !a.home && a.loading == "" && !a.focus &&
		!a.showMenu && !a.showStyle && !a.showPages && !a.showSetup &&
		!a.showHelp && !a.settingsUI.over && !a.penDock.guide &&
		!a.tourUI.on && !a.paletteUI.on && !a.stickerUI.on && !a.exportUI.on &&
		!a.linkUI.on && !a.findUI.on && !a.cv.ZoomWindowOn() && !a.cv.HasSelection() &&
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
)

// Use dot's own pen choices, history and colour bar, not simulated taps.
func (a *App) penDockAction(i int) {
	switch i {
	case dockPen, dockHighlight, dockErase:
		t := [...]canvas.Tool{canvas.Pen, canvas.Highlighter, canvas.Eraser}[i]
		if a.toolActive(t) {
			a.showStyle = true
			a.styleFull = false
		} else {
			a.cv.SetTool(t)
			a.arrowSel, a.cv.SelectBox = false, false
		}
	case dockUndo:
		a.undo()
	case dockRedo:
		a.redo()
	case dockHide:
		a.penDock.collapsed = true
	case dockShow:
		a.penDock.collapsed = false
	}
}

// At 110% (the smallest tablet scale), 44 units are 48 logical dp.
// In a short split pane, turn the rail sideways instead of clipping it.
func penDockPlacement(gtx C) (layout.Axis, image.Rectangle) {
	return penDockBounds(gtx, 76)
}

func penDockBounds(gtx C, margin unit.Dp) (layout.Axis, image.Rectangle) {
	size := gtx.Constraints.Max
	cell := scaled(gtx, 44.0/36).Dp(36)
	m := gtx.Dp(10)
	axis := layout.Vertical
	area := image.Rectangle{Min: image.Pt(m, gtx.Dp(margin)), Max: image.Pt(size.X-m, size.Y-gtx.Dp(margin))}
	if area.Dy() < 6*cell+2*gtx.Dp(4) {
		axis = layout.Horizontal
	}
	if area.Dy() < cell+2*gtx.Dp(4) || area.Dx() < cell+2*gtx.Dp(6) ||
		(axis == layout.Horizontal && area.Dx() < 6*cell+2*gtx.Dp(6)) {
		return axis, image.Rectangle{}
	}
	return axis, area
}

func (a *App) penDockView(gtx C) {
	a.penDockIn(gtx, 76, false)
}

func (a *App) penDockIn(gtx C, margin unit.Dp, right bool) {
	if !a.penDockAvailable(gtx) {
		return
	}
	axis, area := penDockBounds(gtx, margin)
	if area.Empty() {
		return
	}
	p := &a.penDock
	start, end := dockPen, dockHide+1
	if p.collapsed {
		start, end = dockShow, dockShow+1
	}
	for i := start; i < end; i++ {
		if p.buttons[i].Clicked(gtx) {
			a.penDockAction(i)
			gtx.Execute(op.InvalidateCmd{})
			if a.showStyle {
				return
			}
			break
		}
	}
	glyphs := [...]glyph{gPen, gHighlight, gEraser, gUndo, gRedo, gMinus, penDockExpand}
	labels := [...]string{"Pen", "Highlighter", "Eraser", "Undo", "Redo", "Collapse PenDock", "Open PenDock"}
	g := gtx
	g.Constraints = layout.Constraints{Max: area.Size()}
	bar := recordWidget(g, func(gtx C) D {
		return pill(gtx, func(gtx C) D {
			start, end := dockPen, dockHide+1
			if p.collapsed {
				start, end = dockShow, dockShow+1
			}
			var parts [6]layout.FlexChild
			for i := start; i < end; i++ {
				parts[i-start] = layout.Rigid(func(gtx C) D {
					active := i <= dockErase && a.toolActive([...]canvas.Tool{canvas.Pen, canvas.Highlighter, canvas.Eraser}[i])
					semantic.DescriptionOp(labels[i]).Add(gtx.Ops)
					return a.iconBtn(scaled(gtx, 44.0/36), &p.buttons[i], glyphs[i], active, labels[i])
				})
			}
			return layout.Flex{Axis: axis, Alignment: layout.Middle}.Layout(gtx, parts[:end-start]...)
		})
	})
	align := layout.W
	if right {
		align = layout.E
	}
	pos := area.Min.Add(align.Position(bar.dims.Size, area.Size()))
	if axis == layout.Horizontal {
		pos = area.Min.Add(layout.S.Position(bar.dims.Size, area.Size()))
	}
	defer op.Offset(pos).Push(gtx.Ops).Pop()
	bar.call.Add(gtx.Ops)
}
