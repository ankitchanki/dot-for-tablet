//go:build android || tabletpreview

package ui

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/canvas"
	"dot/internal/settings"
)

var (
	gDockGrip     = iconGlyph(icons.EditorDragHandle)
	gDockSettings = iconGlyph(icons.ActionSettings)
	gDockAllTools = iconGlyph(icons.ActionBuild)
)

type penDockDrag struct {
	id          pointer.ID
	down, moved bool
	from, delta f32.Point
}

func (a *App) penDockPosition(area image.Rectangle, sz image.Point, axis layout.Axis, defaultRight bool) image.Point {
	p := &a.penDock
	y := a.cfg.PenDockY
	if math.IsNaN(float64(y)) {
		y = 0
	}
	y = max(-1, min(1, y))
	right := defaultRight
	if a.cfg.PenDockEdge != "" {
		right = a.cfg.PenDockEdge == "right"
	}
	if a.cfg.PenDockFollow && p.followState.edge != "" {
		right = p.followState.edge == "right"
	}
	at := area.Min
	if right {
		at.X = area.Max.X - sz.X
	}
	gapY := max(0, area.Dy()-sz.Y)
	at.Y += int(float32(gapY) * (1 + y) / 2)
	if axis == layout.Horizontal {
		at.Y = area.Max.Y - sz.Y
	}
	if p.drag.down && p.drag.moved {
		at = at.Add(image.Pt(int(p.drag.delta.X), int(p.drag.delta.Y)))
		at.X = max(area.Min.X, min(at.X, area.Max.X-sz.X))
		at.Y = max(area.Min.Y, min(at.Y, area.Max.Y-sz.Y))
	}
	return at
}

func (a *App) penDockGrip(gtx C, axis layout.Axis, rect, area image.Rectangle) {
	p := &a.penDock
	if p.collapsed {
		p.drag = penDockDrag{}
		p.gripRect = image.Rectangle{}
		return
	}
	sz := gtx.Dp(32)
	grip := image.Rect(rect.Min.X, rect.Min.Y-sz, rect.Max.X, rect.Min.Y)
	if axis == layout.Horizontal {
		mid := rect.Min.X + rect.Dx()/2
		grip = image.Rect(mid-gtx.Dp(28), rect.Min.Y-sz, mid+gtx.Dp(28), rect.Min.Y)
	}
	if grip.Min.Y < 0 {
		p.gripRect = image.Rectangle{}
		return
	}
	d := &p.drag
	for {
		v, ok := gtx.Event(pointer.Filter{Target: d, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e := v.(pointer.Event)
		switch e.Kind {
		case pointer.Press:
			if !d.down {
				*d = penDockDrag{id: e.PointerID, down: true, from: e.Position}
			}
		case pointer.Drag:
			if d.down && d.id == e.PointerID {
				diff := e.Position.Sub(d.from)
				if d.moved || abs(diff.X)+abs(diff.Y) > float32(gtx.Dp(5)) {
					d.delta, d.moved = diff, true
					p.wheel.open = false
					gtx.Execute(pointer.GrabCmd{Tag: d, ID: d.id})
					gtx.Execute(op.InvalidateCmd{})
				}
			}
		case pointer.Release:
			if !d.down || d.id != e.PointerID {
				continue
			}
			if d.moved {
				deltaAt := e.Position
				edge := "left"
				if deltaAt.X >= float32(area.Min.X+area.Dx()/2) {
					edge = "right"
				}
				roomY := float32(area.Dy() - rect.Dy())
				y := a.cfg.PenDockY
				if axis == layout.Vertical && roomY > 0 {
					y = max(-1, min(1, 2*(float32(rect.Min.Y-area.Min.Y))/roomY-1))
				}
				a.cfg.PenDockEdge, a.cfg.PenDockY = edge, y
				if a.cfg.PenDockFollow {
					a.notify("PenDock moved · Follow pen off")
				}
				a.cfg.PenDockFollow = false
				p.followState = penDockFollow{}
				a.sharePenDockPlacement()
				err := settings.Save(a.collectSettings())
				if edge == "right" {
					diagnosticPenDockEvent("pendock.move.right", err != nil)
				} else {
					diagnosticPenDockEvent("pendock.move.left", err != nil)
				}
				if err != nil {
					a.notify("Couldn't save PenDock position.")
				}
			}
			*d = penDockDrag{}
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Cancel:
			*d = penDockDrag{}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	p.gripRect = grip
	b := clip.Rect(grip).Push(gtx.Ops)
	event.Op(gtx.Ops, d)
	semantic.DescriptionOp("Drag PenDock to the left or right edge").Add(gtx.Ops)
	pointer.CursorGrab.Add(gtx.Ops)
	b.Pop()
	deco := grip
	corner := gtx.Dp(14)
	r := clip.RRect{Rect: deco, NE: corner}
	if rect.Min.X+rect.Dx()/2 > gtx.Constraints.Max.X/2 {
		r = clip.RRect{Rect: deco, NW: corner}
	}
	paint.FillShape(gtx.Ops, cSurface, r.Op(gtx.Ops))
	gs := gtx.Dp(18)
	at := image.Pt(deco.Min.X+(deco.Dx()-gs)/2, deco.Min.Y+(deco.Dy()-gs)/2)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	gDockGrip(gtx, gs, cMuted)
}

func (a *App) penDockWorkspace(gtx C) bool {
	if !a.penDockAvailable(gtx) || a.penDock.fullTools {
		return false
	}
	_, r := penDockBoundsFor(gtx, 76, a.penDockSlots())
	return !r.Empty()
}

// Chrome remains in place while a transient panel temporarily hides PenDock.
func (a *App) tabletReaderCompact(gtx C) bool {
	return !a.home && !a.penDock.fullTools && !a.tourUI.on &&
		!a.cv.ZoomWindowOn() && gtx.Constraints.Max.X >= gtx.Dp(210) &&
		(a.cfg.PenDock || a.outlineSource() != "")
}

func (a *App) penDockMiniBar(gtx C) D {
	if a.goHomeBtn.Clicked(gtx) {
		a.goHome()
	}
	width := gtx.Constraints.Max.X
	back := layout.Rigid(func(g C) D {
		return a.iconBtnFeedback(g, &a.goHomeBtn, iconGlyph(icons.NavigationArrowBack), false, "Back to notebooks", false)
	})
	pages := layout.Rigid(func(g C) D { return a.iconBtnFeedback(g, &a.pagesBtn, gPages, a.showPages, "Pages", false) })
	more := layout.Rigid(func(g C) D {
		return a.iconBtnFeedback(g, &a.menuBtn, iconGlyph(icons.NavigationMoreHoriz), a.showMenu, "More reader actions", false)
	})
	row := layout.Flex{Alignment: layout.Middle}
	if a.inSplit || width < gtx.Dp(310) {
		return pill(gtx, func(g C) D { return row.Layout(g, back, pages, more) })
	}
	title := layout.Rigid(func(g C) D {
		g.Constraints.Max.X = min(g.Constraints.Max.X, min(g.Dp(240), width-g.Dp(133)))
		st := material.Body2(a.th, a.baseName())
		st.Color, st.MaxLines = cText, 1
		return layout.Inset{Left: 6, Right: 6}.Layout(g, st.Layout)
	})
	gtx.Constraints.Min.X = width
	return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
		layout.Rigid(func(g C) D { return pill(g, func(g C) D { return row.Layout(g, back, title) }) }),
		layout.Rigid(func(g C) D { return pill(g, func(g C) D { return row.Layout(g, pages, more) }) }),
	)
}

// Keep feature access even with the drawing and page-action strips hidden.
func (a *App) tabletReaderExtraActions(gtx C) D {
	if !a.tabletReaderCompact(gtx) {
		return D{}
	}
	tool := &a.penDock.navTools
	if tool.Clicked(gtx) {
		a.penDock.wheel.open = false
		a.penDock.fullTools = true
		a.showMenu = false
		a.redraw()
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(g C) D { return a.menuRow(g, tool, gDockAllTools, "Show drawing tools", "") }),
		layout.Rigid(func(g C) D { return a.menuRow(g, &a.setupBtn, gSetup, "Page setup", "") }),
		layout.Rigid(func(g C) D { return a.menuRow(g, &a.zoomBtn, gZoomWin, "Zoom writing window", "") }),
		layout.Rigid(func(g C) D { return a.menuRow(g, &a.stickersBtn, gStickers, "Stickers", "") }),
		layout.Rigid(func(g C) D {
			if a.isPane {
				return D{}
			}
			return a.menuRow(g, &a.splitBtn, gSplit, "Open a second notebook", "")
		}),
	)
}

func (a *App) penDockHideTools(gtx C) D {
	p := &a.penDock
	if !p.fullTools || !(a.penDockAvailable(gtx) || a.outlineSource() != "" || a.pageNotesParent != nil) {
		return D{}
	}
	if p.hideTools.Clicked(gtx) {
		p.fullTools = false
	}
	return pill(gtx, func(g C) D { return a.iconBtnFeedback(g, &p.hideTools, gDockAllTools, true, "Hide all tools", false) })
}

func (a *App) penDockStyleIntercept() bool {
	if !a.cfg.PenDock || a.penDockInactive() || a.home || a.focus || (a.cv.Tool != canvas.Pen && a.cv.Tool != canvas.Highlighter) {
		return false
	}
	a.penDockToggleWheel(a.cv.Tool == canvas.Highlighter)
	a.showStyle = false
	return true
}

func (a *App) sharePenDockPlacement() {
	for _, other := range []*App{a.penDock.split.peer, a.pane, a.pageNotesParent} {
		if other == nil || other == a {
			continue
		}
		other.cfg.PenDockEdge, other.cfg.PenDockY = a.cfg.PenDockEdge, a.cfg.PenDockY
		other.cfg.PenDockFollow = a.cfg.PenDockFollow
		other.penDock.followState = penDockFollow{}
	}
}
