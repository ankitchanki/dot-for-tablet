package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/canvas"
)

// Split view: the window divides in two, and the right side is a whole
// second dot! (it starts on Home, to open or start any notebook). Drag the
// bar in the middle to share the width. The side clicked last has the
// keyboard.

// closeLeftSide saves the left side's notebook and lets the right side
// have the whole window (undo history, tools and all).
func (a *App) closeLeftSide() bool {
	p := a.pane
	if p == nil {
		return false
	}
	if !a.saveTabForClose() {
		if a.paneActive {
			p.notify(a.toast)
		}
		return false
	}
	p.isPane, p.keysOff = false, false
	a.pane, a.promote = nil, p
	p.updateTitle()
	return true
}

// swapSides puts the left notebook on the right and the right on the
// left. The left side owns the window, so the right one takes it over (as
// when the left side closes) with the left one as its pane; each keeps
// its width and whether it has the keyboard.
func (a *App) swapSides() {
	p := a.pane
	if p == nil {
		return
	}
	a.pane, a.isPane = nil, true
	p.pane, p.isPane = a, false
	p.splitFrac, p.paneActive = 1-a.splitFrac, !a.paneActive
	p.splitHover, a.splitHover = a.splitHover, false
	a.promote = p
	p.updateTitle()
}

// toggleSplit opens the right side on Home, or closes it (saving it).
func (a *App) toggleSplit() {
	if a.pageNotesParent != nil {
		return
	}
	if a.pageNotesActive() {
		a.closePageNotes()
		return
	}
	if a.pane != nil {
		if !a.pane.saveTabForClose() {
			a.notify(a.pane.toast)
			return
		}
		a.pane, a.paneActive = nil, false
		return
	}
	p := newApp(a.w, a.th, a.exp, a.in, a.opts)
	p.tabletSession = a.tabletSession // one foreground window, not one timer per pane
	p.isPane = true
	p.home = true
	p.scanNotes()
	a.pane, a.paneActive = p, true
	if readerMenuV2 || a.splitFrac == 0 {
		a.splitFrac = 0.5
	}
}

// Tags for noticing which side was clicked.
var leftSide, rightSide = new(int), new(int)

// layoutWindow lays out the window: one app, or two side by side.
func (a *App) layoutWindow(gtx C) {
	a.tabletRadialClearBounds()
	a.backupParent = nil
	if a.pane != nil {
		a.pane.backupParent = a
	}
	defer a.reportPDFs()
	if a.pageNotesActive() {
		a.layoutPDFPageNotes(gtx)
		return
	}
	p := a.pane
	if p == nil {
		a.configurePenDockSplit(nil, false)
		a.keysOff, a.inSplit = false, false
		a.tabletRadialSetBounds(image.Rectangle{Max: gtx.Constraints.Max})
		a.layout(gtx)
		return
	}
	if p.closeSide.Clicked(gtx) {
		p.drainCloseDraft(gtx)
		a.toggleSplit()
		if a.pane == nil {
			a.layoutWindow(gtx)
			return
		}
	}
	if a.closeSide.Clicked(gtx) {
		a.drainCloseDraft(gtx)
		if a.closeLeftSide() {
			a.promote.layoutWindow(gtx)
			return
		}
	}
	if a.swapBtn.Clicked(gtx) {
		a.swapSides()
		a.promote.layoutWindow(gtx)
		return
	}
	size := gtx.Constraints.Max
	div := gtx.Dp(10)

	head, wide := 0, true
	a.updateSplitPaneFromTouches(gtx)
	if touchUI {
		wide = splitWide(gtx)
		head = splitTabsHeight(gtx)
		a.updateSplitTabs(gtx, wide, false)
		a.splitTabsHeader(gtx, head, false)
	}
	// Dragging the middle bar.
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.splitFrac, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Press:
				a.splitDrag = true
			case pointer.Drag:
				a.splitFrac = max(0.2, min(0.8, e.Position.X/float32(size.X)))
			default:
				a.splitDrag = false
			}
		}
	}
	a.configurePenDockSplit(p, !wide)
	if wide {
		defer a.settleSplitPenDock(gtx, p)
	}
	a.keysOff, p.keysOff = a.paneActive, !a.paneActive
	a.inSplit, p.inSplit = true, true
	left := int(float32(size.X)*a.splitFrac) - div/2
	right := image.Rect(left+div, head, size.X, size.Y)

	side := func(r image.Rectangle, tag *int, draw func(C)) {
		if tag == rightSide {
			p.tabletRadialSetBounds(r)
		} else {
			a.tabletRadialSetBounds(r)
		}
		t := op.Offset(r.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		cl := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
		draw(g)
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, tag)
		pass.Pop()
		cl.Pop()
		t.Pop()
	}
	if !wide {
		body := image.Rect(0, head, size.X, size.Y)
		if a.paneActive {
			side(body, rightSide, p.layout)
		} else {
			side(body, leftSide, a.layout)
		}
		return
	}
	side(image.Rect(0, head, left, size.Y), leftSide, a.layout)
	side(right, rightSide, p.layout)
	// A ✕ in each side's top-left corner closes that side (below the
	// toolbar when the toolbar reaches the corner).
	closeBtn := func(x int, app *App) {
		if app.home { // Home has it in its header
			return
		}
		y := gtx.Dp(10)
		if d := app.lastDock; !app.home && d.Dx() > 0 && d.Min.X < gtx.Dp(64) {
			y = d.Max.Y + gtx.Dp(8)
		}
		t := op.Offset(image.Pt(x+gtx.Dp(10), y)).Push(gtx.Ops)
		pill(gtx, func(gtx C) D { return a.iconBtn(gtx, &app.closeSide, gClose, false, "Close this side") })
		t.Pop()
	}
	if head == 0 {
		closeBtn(0, a)
		closeBtn(right.Min.X, p)
	}

	// The middle bar, with a grip; the active side's edge is lit.
	bar := image.Rect(left, head, left+div, size.Y)
	paint.FillShape(gtx.Ops, canvas.DeskColor, clip.Rect(bar).Op())
	col := cBorder
	if a.splitDrag {
		col = cAccent
	}
	paint.FillShape(gtx.Ops, col, clip.Rect{Min: image.Pt(bar.Min.X+div/2-1, bar.Min.Y), Max: image.Pt(bar.Min.X+div/2+1, size.Y)}.Op())
	grip := image.Rect(bar.Min.X+2, size.Y/2-gtx.Dp(22), bar.Max.X-2, size.Y/2+gtx.Dp(22))
	paint.FillShape(gtx.Ops, col, clip.UniformRRect(grip, gtx.Dp(3)).Op(gtx.Ops))
	edge := image.Rect(0, head, left, head+gtx.Dp(2))
	if a.paneActive {
		edge = image.Rect(right.Min.X, head, right.Max.X, head+gtx.Dp(2))
	}
	paint.FillShape(gtx.Ops, cAccent, clip.Rect(edge).Op())
	area := clip.Rect(bar.Inset(-gtx.Dp(2))).Push(gtx.Ops)
	event.Op(gtx.Ops, &a.splitFrac)
	pointer.CursorColResize.Add(gtx.Ops)
	area.Pop()

	// Hovering the bar shows a ⇄ above the grip that swaps the sides.
	m := op.Record(gtx.Ops)
	dims := pill(gtx, func(gtx C) D { return a.iconBtn(gtx, &a.swapBtn, gSwap, false, "Swap sides") })
	swap := m.Stop()
	at := image.Pt(bar.Min.X+div/2-dims.Size.X/2, grip.Min.Y-gtx.Dp(10)-dims.Size.Y)
	btn := image.Rectangle{Min: at, Max: at.Add(dims.Size)}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.splitHover, Kinds: pointer.Enter | pointer.Leave | pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			a.splitHover = e.Kind != pointer.Leave
		}
	}
	hover := clip.Rect(bar.Inset(-gtx.Dp(4)).Union(btn)).Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.splitHover)
	pass.Pop()
	hover.Pop()
	if (a.splitHover || a.swapBtn.Hovered()) && !a.splitDrag {
		t := op.Offset(at).Push(gtx.Ops)
		swap.Add(gtx.Ops)
		t.Pop()
	}
}
