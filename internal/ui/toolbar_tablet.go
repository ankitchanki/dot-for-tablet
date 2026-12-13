//go:build android || tabletpreview

package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"dot/internal/settings"
)

type tabletBarState struct {
	edge         [4]widget.Clickable
	align        [3]widget.Clickable
	height, side [2]widget.Clickable
	reset        widget.Clickable
	lock, zoom   widget.Bool
	tools        widget.List
	custom       bool
}

var toolbarEdges = [...]string{"", "bottom", "left", "right"}
var toolbarAlign = [...]string{"left", "", "right"}

func (a *App) toolbarSettingsClicks(gtx C) {
	s, p := &a.barUI, &a.cfg.TabletLayout
	old := *p
	if s.lock.Update(gtx) {
		p.Locked = s.lock.Value
	} else {
		s.lock.Value = p.Locked
	}
	// Drain queued clicks even when locked. Never replay one after unlocking.
	edit := !old.Locked && !p.Locked
	for i := range s.edge {
		if s.edge[i].Clicked(gtx) && edit {
			p.Edge = toolbarEdges[i]
		}
	}
	for i := range s.align {
		if s.align[i].Clicked(gtx) && edit && p.Edge != "left" && p.Edge != "right" {
			p.Align = toolbarAlign[i]
		}
	}
	for i := range s.side {
		if s.height[i].Clicked(gtx) && edit {
			p.ZoomTop = i == 0
		}
		if s.side[i].Clicked(gtx) && edit {
			p.ZoomLeft = i == 0
		}
	}
	if s.zoom.Update(gtx) && edit {
		p.AlwaysZoom = s.zoom.Value
	}
	if s.reset.Clicked(gtx) && edit {
		*p = settings.TabletLayout{}
	}
	s.zoom.Value = p.AlwaysZoom
	if old != *p {
		if err := settings.Save(a.collectSettings()); err != nil {
			a.notify("Couldn't save toolbar layout")
		}
	}
}

func (a *App) toolbarRows() []setting {
	s, p := &a.barUI, a.cfg.TabletLayout
	// Both settings surfaces use the same controls. Locked rows remain legible.
	control := func(w layout.Widget) layout.Widget {
		if !p.Locked {
			return w
		}
		return func(gtx C) D {
			defer paint.PushOpacity(gtx.Ops, .55).Pop()
			return w(gtx.Disabled())
		}
	}
	pick := func(segs ...segment) layout.Widget { return control(func(gtx C) D { return segmented(gtx, a, segs) }) }
	rows := []setting{
		{"Lock positions", "Unlock to change the toolbar or zoom.", func(gtx C) D { return a.onOff(gtx, &s.lock, "Lock positions") }},
		{"Toolbar edge", "Swipe along the bar to reach more tools.", pick(segment{&s.edge[0], "Top", p.Edge == ""}, segment{&s.edge[1], "Bottom", p.Edge == "bottom"}, segment{&s.edge[2], "Left", p.Edge == "left"}, segment{&s.edge[3], "Right", p.Edge == "right"})},
	}
	if p.Edge != "left" && p.Edge != "right" {
		rows = append(rows, setting{"Alignment", "", pick(segment{&s.align[0], "Left", p.Align == "left"}, segment{&s.align[1], "Centre", p.Align == ""}, segment{&s.align[2], "Right", p.Align == "right"})})
	}
	return append(rows,
		setting{"Zoom edge", "", pick(segment{&s.height[0], "Top", p.ZoomTop}, segment{&s.height[1], "Bottom", !p.ZoomTop})},
		setting{"Zoom side", "", pick(segment{&s.side[0], "Left", p.ZoomLeft}, segment{&s.side[1], "Right", !p.ZoomLeft})},
		setting{"Always show zoom", "Keep zoom visible when the eye hides other buttons.", control(func(gtx C) D { return a.onOff(gtx, &s.zoom, "Always show zoom") })},
		setting{"Reset layout", "Restore just the toolbar and zoom defaults.", control(func(gtx C) D { return a.flatButton(gtx, &s.reset, gUndo, "Reset", false) })},
	)
}

// Each bar occupies a measured rectangle, not a guess based on paper size or
// DPI. Keep the selected edge, moving inward only when two controls would
// otherwise touch. The remaining centre is available for panels and PenDock.
type tabletSlots struct {
	bounds, free image.Rectangle
	gap          int
	used         [5]image.Rectangle
	n            int
}

func (s *tabletSlots) place(sz image.Point, dir layout.Direction, bottom bool) image.Rectangle {
	pos := s.bounds.Min.Add(dir.Position(sz, s.bounds.Size()))
	r := image.Rectangle{Min: pos, Max: pos.Add(sz)}
	for _, item := range s.used[:s.n] {
		if item.Inset(-s.gap).Overlaps(r) {
			dy := item.Max.Y + s.gap - r.Min.Y
			if bottom {
				dy = item.Min.Y - s.gap - r.Max.Y
			}
			r = r.Add(image.Pt(0, dy))
		}
	}
	s.used[s.n] = r
	s.n++
	if bottom {
		s.free.Max.Y = min(s.free.Max.Y, r.Min.Y-s.gap)
	} else {
		s.free.Min.Y = max(s.free.Min.Y, r.Max.Y+s.gap)
	}
	return r
}

// Use the existing buttons and favourites, including their native click
// handlers. Only excess tools scroll, never the dock itself.
func (a *App) tabletToolStrip(gtx C, axis layout.Axis) D {
	list := &a.barUI.tools
	if list.Axis != axis {
		list.Position = layout.Position{}
		list.Axis = axis
	}
	gtx.Constraints.Min = image.Point{}
	bar := recordWidget(gtx, func(gtx C) D {
		return list.Layout(gtx, 1, func(gtx C, _ int) D { return a.dockOn(gtx, axis) })
	})
	defer clip.Rect{Max: bar.dims.Size}.Push(gtx.Ops).Pop()
	bar.call.Add(gtx.Ops)
	return bar.dims
}

func drawTabletBar(gtx C, b recorded, r image.Rectangle) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	b.call.Add(gtx.Ops)
}

func (a *App) tabletNotebookBars(gtx C) bool {
	p := a.cfg.TabletLayout
	p.Locked = false // locking the default must not change its appearance
	sz := gtx.Constraints.Max
	// A tour has its own spotlight geometry. The magnified writing strip
	// owns the bottom edge; never place a toolbar on top of that strip.
	if p == (settings.TabletLayout{}) || a.tourUI.on || a.cv.ZoomWindowOn() || a.inSplit || sz.X < gtx.Dp(330) || sz.Y < gtx.Dp(285) {
		if a.barUI.custom {
			a.lastDock = image.Rectangle{}
			a.barUI.custom = false
		}
		return false
	}
	a.barUI.custom = true
	r := (image.Rectangle{Max: sz}).Inset(gtx.Dp(10))
	slots := tabletSlots{bounds: r, free: r, gap: gtx.Dp(8)}
	g := gtx
	g.Constraints = layout.Constraints{Max: r.Size()}
	add := func(dir layout.Direction, bottom bool, w layout.Widget) image.Rectangle {
		b := recordWidget(g, w)
		pos := slots.place(b.dims.Size, dir, bottom)
		drawTabletBar(gtx, b, pos)
		return pos
	}
	a.tourUI.actions, a.tourUI.menu, a.tourUI.zoom = image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	if !a.focus {
		a.tourUI.menu = add(layout.SW, true, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(a.menuPill), layout.Rigid(a.tabletTitleFallback(false)), layout.Rigid(func(gtx C) D { return layout.Inset{Left: 8}.Layout(gtx, a.cornersPill) }))
		})
		if p.AlwaysZoom || a.cfg.KeepButtons {
			dir := layout.SE
			if p.ZoomTop {
				dir = layout.NE
			}
			if p.ZoomLeft {
				dir = layout.SW
				if p.ZoomTop {
					dir = layout.NW
				}
			}
			a.tourUI.zoom = add(dir, !p.ZoomTop, a.zoomPill)
		}
	}
	vertical := p.Edge == "left" || p.Edge == "right"
	if !vertical {
		dir := layout.N
		bottom := p.Edge == "bottom"
		if bottom {
			dir = layout.S
		}
		switch p.Align {
		case "left":
			dir = layout.NW
			if bottom {
				dir = layout.SW
			}
		case "right":
			dir = layout.NE
			if bottom {
				dir = layout.SE
			}
		}
		a.lastDock = add(dir, bottom, func(gtx C) D { return a.tabletToolStrip(gtx, layout.Horizontal) })
	}
	if !a.focus && (a.cfg.KeepButtons || a.showPages || a.showSetup || a.showHelp || a.stickerUI.on) {
		add(layout.NW, false, func(gtx C) D { return pill(gtx, a.undoButtons) })
		a.tourUI.actions = add(layout.NE, false, func(gtx C) D { return pill(gtx, a.pageButtons) })
	}
	inner := slots.free
	if vertical {
		g.Constraints.Max = inner.Size()
		strip := recordWidget(g, func(gtx C) D { return a.tabletToolStrip(gtx, layout.Vertical) })
		side := layout.W
		if p.Edge == "right" {
			side = layout.E
		}
		pos := inner.Min.Add(side.Position(strip.dims.Size, inner.Size()))
		a.lastDock = image.Rectangle{Min: pos, Max: pos.Add(strip.dims.Size)}
		drawTabletBar(gtx, strip, a.lastDock)
		if side == layout.W {
			inner.Min.X = a.lastDock.Max.X + slots.gap
		} else {
			inner.Max.X = a.lastDock.Min.X - slots.gap
		}
	}
	a.tourUI.dock = a.lastDock
	a.pairedMenu = image.Rectangle{}
	if !inner.Empty() {
		a.tabletInnerPanels(gtx, inner, p.Edge)
	}
	a.pagesPopup.anchor = pagesButtonRect(gtx, a.tourUI.actions, false)
	dock := a.penDockRailRect()
	if !dock.Empty() {
		dock = dock.Add(inner.Min)
	}
	a.tabletPagesPopup(gtx, dock)
	a.selectionBar(gtx)
	a.focusHintView(gtx)
	return true
}

func (a *App) tabletInnerPanels(gtx C, r image.Rectangle, edge string) {
	if !a.focus {
		dp := func(px int) unit.Dp { return unit.Dp(float32(px) / gtx.Metric.PxPerDp) }
		max := gtx.Constraints.Max
		dir, in, fits := a.workPanelPlacement(gtx, dp(r.Min.Y), dp(r.Min.X), dp(max.X-r.Max.X), dp(max.Y-r.Max.Y))
		if a.showSetup && fits {
			at(gtx, dir, in, a.setupPanel)
		}
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	if !a.focus && !a.showMenu {
		if !a.showSetup && a.stickerUI.on {
			at(gtx, layout.E, layout.Inset{}, a.stickerPanel)
		}
	}
	if a.showStyle {
		align, w := layout.N, a.stylePanel
		if edge == "bottom" {
			align = layout.S
		}
		if a.quickFor() {
			w = a.quickBar
		}
		at(gtx, align, layout.Inset{}, w)
	}
	a.findClicks(gtx)
	if a.findUI.on {
		at(gtx, layout.NE, layout.Inset{}, a.findBar)
	}
	if a.cfg.PenDock {
		a.penDockIn(gtx, 0, edge == "left")
	}
}

// Leave room for the 44 dp pills, 8 dp gaps, and a little breathing
// space. On custom layouts use a conservative bound for stacked rows:
// measuring widgets a second time could consume their input.
func (a *App) tabletPDFMargins(gtx C) {
	sz, p := gtx.Constraints.Max, a.cfg.TabletLayout
	p.Locked = false
	compact := a.tabletReaderCompact(gtx)
	custom := !compact && p != (settings.TabletLayout{}) && !a.inSplit && sz.X >= gtx.Dp(330) && sz.Y >= gtx.Dp(285)
	top, bottom, side := 1, 1, 0
	if custom {
		top = 0
		if p.AlwaysZoom || a.cfg.KeepButtons {
			if p.ZoomTop {
				top++
			} else if p.ZoomLeft || sz.X < gtx.Dp(600) {
				bottom++
			}
		}
		switch p.Edge {
		case "left", "right":
			side = 64
		case "bottom":
			bottom++
		default:
			top++
		}
		if a.cfg.KeepButtons {
			top++
		}
		top = max(1, top)
	} else if a.cfg.KeepButtons {
		side = 64 // narrow layouts move actions to a right-hand rail
	}
	if compact && (p.AlwaysZoom || a.cfg.KeepButtons) {
		if p.ZoomTop {
			top++
		} else if p.ZoomLeft {
			bottom++
		}
	}
	above, below := gtx.Dp(unit.Dp(64+52*(top-1))), gtx.Dp(unit.Dp(64+52*(bottom-1)))
	if a.cfg.PenDock {
		// A short pane rotates the actual 44 dp cells into a bottom row.
		// Vertical docks sit inside an extra 10 dp inset on custom layouts.
		side = 72
		room := sz.Y - 2*gtx.Dp(76)
		if custom {
			side = 82
			room = sz.Y - above - below
		}
		if room < a.penDockSlots()*scaled(gtx, 44.0/36).Dp(36)+2*gtx.Dp(4) {
			if custom {
				below += gtx.Dp(56)
			} else {
				below = gtx.Dp(132)
			}
		}
	}
	a.cv.PDFPadding(gtx.Dp(unit.Dp(side)), above, below)
}
