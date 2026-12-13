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
	"gioui.org/unit"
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
	start       image.Point
}

func (a *App) penDockEdge(defaultRight bool) string {
	edge := a.cfg.PenDockEdge
	if a.cfg.PenDockFollow && a.penDock.followState.edge != "" {
		edge = a.penDock.followState.edge
	}
	switch edge {
	case "top", "left", "right":
		return edge
	}
	if defaultRight {
		return "right"
	}
	return "left"
}

// Keep the complete set of tools in the top slot, or fall back to a side
// on a pane too narrow to hold a horizontal rail.
func penDockTopFits(gtx C, area image.Rectangle, count int) bool {
	cell := scaled(gtx, 44.0/36).Dp(36)
	return !area.Empty() && area.Dx() >= count*cell+2*gtx.Dp(6)
}

func penDockSnapTarget(area image.Rectangle, p f32.Point, reach int, top bool) string {
	mid := area.Min.Add(area.Size().Div(2))
	if top && p.Y <= float32(area.Min.Y+reach) && abs(p.X-float32(mid.X)) <= float32(max(2*reach, area.Dx()/4)) {
		return "top"
	}
	if abs(p.Y-float32(mid.Y)) <= float32(reach) {
		if p.X <= float32(area.Min.X+reach) {
			return "left"
		}
		if p.X >= float32(area.Max.X-reach) {
			return "right"
		}
	}
	return ""
}

// Informational only: no input handlers, layout space, or persisted overlay.
func penDockSnapGuides(gtx C, area image.Rectangle, d penDockDrag, top bool) {
	if !d.down || !d.moved {
		return
	}
	target := penDockSnapTarget(area, d.from.Add(d.delta), gtx.Dp(52), top)
	mid := area.Min.Add(area.Size().Div(2))
	thickness, length := gtx.Dp(9), gtx.Dp(52)
	draw := func(edge string, r image.Rectangle) {
		c := cText
		c.A = 55
		if target == edge {
			c = withAlpha(cAccent, 0xd7)
		}
		paint.FillShape(gtx.Ops, c, clip.UniformRRect(r, thickness/2).Op(gtx.Ops))
	}
	draw("left", image.Rect(area.Min.X+2, mid.Y-length/2, area.Min.X+2+thickness, mid.Y+length/2))
	draw("right", image.Rect(area.Max.X-2-thickness, mid.Y-length/2, area.Max.X-2, mid.Y+length/2))
	if top {
		draw("top", image.Rect(mid.X-length/2, area.Min.Y+2, mid.X+length/2, area.Min.Y+2+thickness))
	}
}

func (a *App) penDockPosition(area image.Rectangle, sz image.Point, axis layout.Axis, defaultRight bool) image.Point {
	p := &a.penDock
	y := a.cfg.PenDockY
	if math.IsNaN(float64(y)) {
		y = 0
	}
	y = max(-1, min(1, y))
	edge := a.penDockEdge(defaultRight)
	at := area.Min
	if edge == "right" || edge == "top" && axis != layout.Horizontal && defaultRight {
		at.X = area.Max.X - sz.X
	}
	gapY := max(0, area.Dy()-sz.Y)
	at.Y += int(float32(gapY) * (1 + y) / 2)
	if axis == layout.Horizontal {
		at.Y = area.Max.Y - sz.Y
		if edge == "top" {
			at.X = area.Min.X + (area.Dx()-sz.X)/2
			at.Y = area.Min.Y
		}
	}
	if p.drag.down && p.drag.moved {
		at = at.Add(image.Pt(int(p.drag.delta.X), int(p.drag.delta.Y)))
		at.X = max(area.Min.X, min(at.X, area.Max.X-sz.X))
		at.Y = max(area.Min.Y, min(at.Y, area.Max.Y-sz.Y))
	}
	return at
}

func (a *App) penDockGrip(gtx C, axis layout.Axis, rect, area image.Rectangle, canTop bool) {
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
				*d = penDockDrag{id: e.PointerID, down: true, from: e.Position, start: rect.Min}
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
				edge := penDockSnapTarget(area, e.Position, gtx.Dp(52), canTop)
				y := a.cfg.PenDockY
				if edge == "left" || edge == "right" {
					y = 0
				} else if edge == "" {
					edge = "left"
					if e.Position.X >= float32(area.Min.X+area.Dx()/2) {
						edge = "right"
					}
					roomY := float32(area.Dy() - rect.Dy())
					if axis == layout.Vertical && roomY > 0 {
						top := float32(d.start.Y) + e.Position.Y - d.from.Y
						y = max(-1, min(1, 2*(top-float32(area.Min.Y))/roomY-1))
					} else if a.cfg.PenDockEdge == "top" && area.Dy() > 0 {
						y = max(-1, min(1, 2*(e.Position.Y-float32(area.Min.Y))/float32(area.Dy())-1))
					}
				}
				a.cfg.PenDockEdge, a.cfg.PenDockY = edge, y
				if edge == "top" {
					p.fullTools = false
				}
				if a.cfg.PenDockFollow {
					a.notify("PenDock moved · Follow pen off")
				}
				a.cfg.PenDockFollow = false
				p.followState = penDockFollow{}
				a.sharePenDockPlacement()
				err := settings.Save(a.collectSettings())
				diagnosticPenDockEvent("pendock.move."+edge, err != nil)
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
	semantic.DescriptionOp("Drag PenDock to the top, left or right slot").Add(gtx.Ops)
	pointer.CursorGrab.Add(gtx.Ops)
	b.Pop()
	deco := grip
	corner := gtx.Dp(14)
	r := clip.RRect{Rect: deco, NE: corner}
	if axis == layout.Horizontal {
		r.NW = corner
	} else if rect.Min.X+rect.Dx()/2 > gtx.Constraints.Max.X/2 {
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
	width := gtx.Constraints.Max.X
	headerActions := readerMenuV2 && width >= gtx.Dp(455)
	labels := headerActions && width >= gtx.Dp(795)
	a.readerSetHeaderAvailable(headerActions)
	a.readerChrome.titlePageCount = headerActions
	row := layout.Flex{Alignment: layout.Middle}
	back := func(g C) D {
		return readerControlTile(g, func(g C) D {
			return a.tabletLibraryBack(g, &a.goHomeBtn, iconGlyph(icons.NavigationChevronLeft), false, false, a.goHome)
		})
	}
	for i := range a.penDock.readerTips {
		a.penDock.readerTips[i].bounds = image.Rectangle{}
	}
	right := recordWidget(gtx, func(g C) D {
		old := a.deferReaderTips
		a.deferReaderTips = true
		defer func() { a.deferReaderTips = old }()
		g.Constraints.Min = image.Point{}
		x := 0
		gap := 8
		if labels {
			gap = 10
		}
		items := make([]layout.FlexChild, 0, 11)
		add := func(ix int, anchor *image.Rectangle, label string, w layout.Widget) {
			tip := &a.penDock.readerTips[ix]
			tip.label = label
			if len(items) > 0 {
				items = append(items, layout.Rigid(func(g C) D {
					n := g.Dp(unit.Dp(gap))
					x += n
					return D{Size: image.Pt(n, 0)}
				}))
			}
			items = append(items, layout.Rigid(func(g C) D {
				d := readerControlTile(g, w)
				tip.bounds = image.Rect(x, 0, x+d.Size.X, d.Size.Y)
				tip.observe(g, d.Size)
				if anchor != nil {
					*anchor = tip.bounds
				}
				x += d.Size.X
				return d
			}))
		}
		a.readerChrome.display, a.readerChrome.layer, a.exportUI.sharePopover.anchor = image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
		if headerActions {
			add(0, &a.exportUI.sharePopover.anchor, "Share as PDF", func(g C) D { return a.readerShareButton(g, labels, true) })
			add(1, nil, "Search", func(g C) D {
				if labels {
					return a.readerTileLabel(g, &a.readerExportUI.search, gSearch, "Search", a.paletteUI.on)
				}
				return a.readerSearchControl(g, true)
			})
			add(2, &a.readerChrome.display, "Page Style & Display", a.readerDisplayButton)
		}
		add(3, &a.readerChrome.pages, "Pages", func(g C) D {
			if labels {
				return a.readerTileLabel(g, &a.pagesBtn, gPages, "Pages", a.showPages)
			}
			return a.iconBtnFeedback(g, &a.pagesBtn, gPages, a.showPages, "Pages", false)
		})
		if headerActions {
			add(4, &a.readerChrome.layer, "Layers", func(g C) D { return a.readerLayersButton(g, labels) })
		}
		add(5, nil, "More reader actions", func(g C) D {
			return a.iconBtnFeedback(g, &a.menuBtn, iconGlyph(icons.NavigationMoreHoriz), a.showMenu, "More reader actions", false)
		})
		return row.Layout(g, items...)
	})
	title := layout.Rigid(func(g C) D {
		if a.inSplit || width < gtx.Dp(310) {
			return D{}
		}
		g.Constraints.Max.X = max(0, min(g.Constraints.Max.X, min(g.Dp(260), width-right.dims.Size.X-g.Dp(58))))
		return a.tabletTitle(g)
	})
	left := recordWidget(gtx, func(g C) D {
		g.Constraints.Min = image.Point{}
		return row.Layout(g, layout.Rigid(back), title)
	})
	left.call.Add(gtx.Ops)
	x := max(left.dims.Size.X, width-right.dims.Size.X)
	at := offset(gtx, x, 0)
	right.call.Add(gtx.Ops)
	at.Pop()
	for i := range a.penDock.readerTips {
		tip := &a.penDock.readerTips[i]
		if !tip.bounds.Empty() {
			tip.bounds = tip.bounds.Add(image.Pt(x, 0))
		}
	}
	for _, r := range []*image.Rectangle{&a.readerChrome.pages, &a.readerChrome.display, &a.readerChrome.layer, &a.exportUI.sharePopover.anchor} {
		if !r.Empty() {
			*r = r.Add(image.Pt(x, 0))
		}
	}
	return D{Size: image.Pt(width, max(left.dims.Size.Y, right.dims.Size.Y))}
}

// Draw in pane coordinates so the tooltip can open away from the tablet edge.
func (a *App) drawReaderHeaderPenTooltip(g C, header image.Rectangle) {
	if header.Empty() || a.showMenu || a.showPages || a.settingsUI.over {
		return
	}
	for i := range a.penDock.readerTips {
		tip := &a.penDock.readerTips[i]
		if tip.hover && !tip.bounds.Empty() {
			a.drawTabletControlTooltip(g, tip.bounds.Add(header.Min), tip.label)
			return
		}
	}
}

// Each action has its own silhouette. The gaps have no paint or pointer
// handlers, so the paper remains visible and interactive between controls.
func readerControlTile(gtx C, w layout.Widget) D {
	gtx.Constraints.Min = image.Point{}
	button := recordWidget(gtx, w)
	minSide := gtx.Dp(44)
	size := image.Pt(max(button.dims.Size.X, minSide), minSide)
	surface(gtx, image.Rectangle{Max: size}, gtx.Dp(12))
	defer op.Offset(size.Sub(button.dims.Size).Div(2)).Push(gtx.Ops).Pop()
	button.call.Add(gtx.Ops)
	return D{Size: size}
}

// Keep feature access even with the drawing and page-action strips hidden.
func (a *App) tabletReaderExtraActions(gtx C) D {
	if !a.tabletReaderCompact(gtx) {
		return D{}
	}
	p := &a.penDock
	rows := make([]layout.FlexChild, 0, 12)
	if p.topTools {
		// Top already is a drawing strip. List any tools that had to
		// overflow by name instead of adding a duplicate full toolbar.
		for _, id := range penDockTopExtras {
			if p.topToolMask&(1<<id) != 0 || !a.penDockExtraAvailable(id) {
				continue
			}
			button := &p.overflow[id]
			if button.Clicked(gtx) {
				a.showMenu = false
				a.penDockActivate(gtx, id)
				a.redraw()
			}
			rows = append(rows, layout.Rigid(func(g C) D {
				return a.menuRow(g, button, penDockGlyphs[id], penDockLabels[id], "")
			}))
		}
	} else {
		tool := &p.navTools
		if tool.Clicked(gtx) {
			p.wheel.open = false
			p.fullTools = true
			a.showMenu = false
			a.redraw()
		}
		rows = append(rows, layout.Rigid(func(g C) D {
			return a.menuRow(g, tool, gDockAllTools, "Show drawing tools", "")
		}))
	}
	rows = append(rows,
		layout.Rigid(func(g C) D { return a.menuRow(g, &a.setupBtn, gSetup, "Page setup", "") }),
		layout.Rigid(func(g C) D { return a.menuRow(g, &a.zoomBtn, gZoomWin, "Zoom writing window", "") }),
		layout.Rigid(func(g C) D { return a.menuRow(g, &a.stickersBtn, gStickers, "Stickers", "") }),
		layout.Rigid(func(g C) D {
			if a.isPane {
				return D{}
			}
			label := "Open a second notebook"
			if readerMenuV2 {
				label = "Split view"
			}
			if a.pane != nil {
				label = "Close split view"
			}
			return a.menuRow(g, &a.splitBtn, gSplit, label, "")
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (a *App) penDockHideTools(gtx C) D {
	p := &a.penDock
	if !p.fullTools || !(a.penDockAvailable(gtx) || a.outlineSource() != "" || a.pageNotesParent != nil) {
		return D{}
	}
	if p.hideTools.Clicked(gtx) {
		p.fullTools = false
	}
	return pill(gtx, func(g C) D {
		d := a.iconBtnFeedbackWithTip(g, &p.hideTools, gDockAllTools, true, "Hide all tools", false, false)
		a.tabletBottomHideHovered = p.hideTools.Hovered()
		return d
	})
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
