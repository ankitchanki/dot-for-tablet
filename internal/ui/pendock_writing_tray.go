//go:build android || tabletpreview

package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"dot/internal/canvas"
	"dot/internal/document"
)

const (
	writingTrayPause = 700 * time.Millisecond
	writingTrayIdle  = 4100 * time.Millisecond
	writingTrayGap   = 1450 * time.Millisecond
)

var writingTrayActions = [...]int{dockPen, dockHighlight, dockErase, dockUndo}

type penDockWritingTray struct {
	doc             *document.Document
	last, until     time.Time
	skipUntil       time.Time
	writes          int
	end             f32.Point
	ink             document.Rect
	visible         bool
	discarded       bool
	rect, grip      image.Rectangle
	shift           float32 // retained fraction of pane width
	drag            bool
	dragPointer     pointer.ID
	dragX, oldShift float32
	tools           [len(writingTrayActions)]widget.Clickable
	close           widget.Clickable
}

func (s *penDockWritingTray) reset() {
	s.doc, s.writes, s.visible, s.drag = nil, 0, false, false
	s.last, s.until, s.rect, s.grip = time.Time{}, time.Time{}, image.Rectangle{}, image.Rectangle{}
}

func (s *penDockWritingTray) dismiss() {
	s.reset()
	s.discarded = true // start cooldown using the next frame's clock
}

func (a *App) syncPenDockWritingTray() {
	if a.cfg.PenDock && a.cfg.PenDockWritingTray {
		a.cv.OnStylusWriting = a.penDockWritingStroke
	} else {
		a.cv.OnStylusWriting = nil
		a.penDock.writing.reset()
	}
}

func (a *App) penDockWritingStroke(bounds document.Rect, end f32.Point, at time.Time) {
	p, s := &a.penDock, &a.penDock.writing
	if !a.cfg.PenDockWritingTray || !a.cfg.PenDock || a.penDockInactive() || p.collapsed || p.fullTools ||
		p.wheel.open || p.drag.down || s.discarded || at.Before(s.skipUntil) || a.cv.Tool != canvas.Pen {
		return
	}
	if s.doc != a.doc || at.Sub(s.last) > writingTrayGap || abs(s.end.Y-end.Y) > .18 {
		s.writes, s.ink = 0, bounds
	} else {
		s.ink.Min = f32.Pt(min(s.ink.Min.X, bounds.Min.X), min(s.ink.Min.Y, bounds.Min.Y))
		s.ink.Max = f32.Pt(max(s.ink.Max.X, bounds.Max.X), max(s.ink.Max.Y, bounds.Max.Y))
	}
	s.doc, s.end, s.last = a.doc, end, at
	s.writes = min(3, s.writes+1)
}

// Prefer an above-ink landing slot. If it would cover reader chrome or clip
// in a short pane, try below the written lines, otherwise show no tray.
func writingTrayPlacement(avail image.Rectangle, size image.Point, anchor image.Point, inkTop, inkBottom, gap int, avoid ...image.Rectangle) image.Rectangle {
	if avail.Dx() < size.X || avail.Dy() < size.Y {
		return image.Rectangle{}
	}
	x := max(avail.Min.X, min(avail.Max.X-size.X, anchor.X-size.X/2))
	for _, y := range [...]int{inkTop - gap - size.Y, inkBottom + gap} {
		r := image.Rect(x, y, x+size.X, y+size.Y)
		if !r.In(avail) {
			continue
		}
		free := true
		for _, o := range avoid {
			free = free && !r.Overlaps(o)
		}
		if free {
			return r
		}
	}
	return image.Rectangle{}
}

func (a *App) layoutPenDockWritingTray(gtx C, axis layout.Axis, dockActions []int) bool {
	p, s := &a.penDock, &a.penDock.writing
	if !a.cfg.PenDockWritingTray {
		return false
	}
	now := gtx.Now
	if s.discarded {
		s.skipUntil, s.discarded = now.Add(6*time.Second), false
	}
	if s.doc != a.doc || p.collapsed || p.fullTools || p.drag.down || p.wheel.open || a.showPages ||
		a.featureGuide.open || a.tabletRenameOpen() || a.readerExportOpen() || a.recall.mode != recallOff ||
		a.studyLinks.composer || a.studyLinks.ocr.stage != 0 || a.studyLinks.preview.mark.Item != nil {
		s.reset()
		return false
	}
	if a.cv.InputActive() {
		// The tray never participates in the canvas's active stroke, pinch
		// or scroll. A continuing line may still arm a new tray at pen up.
		if s.visible || !a.cv.WritingActive() {
			s.reset()
		}
		return false
	}
	if s.writes < 2 || s.last.IsZero() || now.IsZero() {
		return false
	}
	ready := s.last.Add(writingTrayPause)
	if now.Before(ready) {
		gtx.Execute(op.InvalidateCmd{At: ready})
		return false
	}
	if !s.visible {
		if now.After(ready.Add(writingTrayPause)) {
			s.reset()
			return false
		}
		s.until = now.Add(writingTrayIdle)
	}
	if !s.drag && !now.Before(s.until) {
		s.reset()
		return false
	}
	if s.close.Clicked(gtx) {
		s.dismiss()
		gtx.Execute(op.InvalidateCmd{})
		return false
	}
	for i, action := range writingTrayActions {
		if s.tools[i].Clicked(gtx) {
			switch action {
			case dockUndo:
				a.undo()
			default:
				if t, ok := dockDrawingTool(action); ok {
					a.cv.SetTool(t)
					a.arrowSel, a.cv.SelectBox = false, false
				}
			}
			s.until = now.Add(writingTrayIdle)
		}
	}
	full := gtx.Constraints.Max
	if full.X <= 0 || full.Y <= 0 {
		s.reset()
		return false
	}
	s.readDrag(gtx, full.X)
	cell := scaled(gtx, 40.0/36).Dp(36)
	gripW, pad := gtx.Dp(27), gtx.Dp(4)
	safe := image.Rect(gtx.Dp(12), gtx.Dp(61), full.X-gtx.Dp(12), full.Y-gtx.Dp(58))
	var reserved [9]image.Rectangle
	reserved[0], reserved[1], reserved[2] = a.tourUI.actions, a.tourUI.zoom, a.tourUI.menu
	n := 3
	if a.cv.CanAddPDFSticky() && a.pageNotesParent == nil {
		a.cv.VisitVisiblePDFPageTops(func(_ *document.Page, page image.Rectangle) {
			if n < len(reserved) {
				box := pageNoteRect(page, reserved[:3], gtx.Dp(40), gtx.Dp(3))
				if !box.Empty() {
					reserved[n], n = box.Inset(-gtx.Dp(4)), n+1
				}
			}
		})
	}
	inkTop := int(math.Floor(float64(s.ink.Min.Y * float32(full.Y))))
	inkBottom := int(math.Ceil(float64(s.ink.Max.Y * float32(full.Y))))
	wanted := int((s.end.X + s.shift) * float32(full.X))
	r := writingTrayPlacement(safe, image.Pt(gripW+(len(writingTrayActions)+1)*cell+2*pad, cell+2*pad),
		image.Pt(wanted, 0), inkTop, inkBottom, gtx.Dp(30), reserved[:n]...)
	if r.Empty() {
		s.reset()
		return false
	}
	s.visible, s.rect = true, r
	// Faded pen dock is a visual cue only: no original hitboxes are
	// emitted, leaving that part of the page free to write on.
	drawWritingTrayGhost(gtx, p.railRect, axis, dockActions)
	p.gripRect = image.Rectangle{}
	paint.FillShape(gtx.Ops, cBorder, clip.UniformRRect(r, gtx.Dp(14)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(r.Inset(1), gtx.Dp(13)).Op(gtx.Ops))
	block(gtx, r, gtx.Dp(14))
	s.grip = image.Rect(r.Min.X+pad, r.Min.Y+pad, r.Min.X+pad+gripW, r.Min.Y+pad+cell)
	g := clip.Rect(s.grip).Push(gtx.Ops)
	event.Op(gtx.Ops, s)
	semantic.DescriptionOp("Drag floating writing tools left or right").Add(gtx.Ops)
	pointer.CursorGrab.Add(gtx.Ops)
	g.Pop()
	{
		glyph := gtx.Dp(14)
		t := op.Offset(s.grip.Min.Add(image.Pt((gripW-glyph)/2, (cell-glyph)/2))).Push(gtx.Ops)
		gDockGrip(gtx, glyph, cMuted)
		t.Pop()
	}
	pos := s.grip.Max.X
	button := func(c *widget.Clickable, glyph glyph, active bool, label string) {
		t := op.Offset(image.Pt(pos, r.Min.Y+pad)).Push(gtx.Ops)
		a.iconBtnFeedbackWithTip(scaled(gtx, 40.0/36), c, glyph, active, label, false, false)
		t.Pop()
		pos += cell
	}
	for i, id := range writingTrayActions {
		tool, isTool := dockDrawingTool(id)
		button(&s.tools[i], penDockGlyphs[id], isTool && a.toolActive(tool), "Quick "+penDockLabels[id])
	}
	button(&s.close, gClose, false, "Dismiss floating writing tools")
	if !s.drag {
		gtx.Execute(op.InvalidateCmd{At: s.until})
	}
	return true
}

func (s *penDockWritingTray) readDrag(gtx C, width int) {
	for {
		v, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e := v.(pointer.Event)
		switch e.Kind {
		case pointer.Press:
			if !s.drag {
				s.drag, s.dragPointer, s.dragX, s.oldShift = true, e.PointerID, e.Position.X, s.shift
			}
		case pointer.Drag:
			if s.drag && e.PointerID == s.dragPointer {
				if d := e.Position.X - s.dragX; abs(d) > float32(gtx.Dp(4)) {
					s.shift = max(-.8, min(.8, s.oldShift+d/float32(width)))
					gtx.Execute(pointer.GrabCmd{Tag: s, ID: e.PointerID})
				}
			}
		case pointer.Release, pointer.Cancel:
			if s.drag && (e.PointerID == s.dragPointer || e.Kind == pointer.Cancel) {
				s.drag = false
				s.until = gtx.Now.Add(writingTrayIdle)
			}
		}
	}
}

func drawWritingTrayGhost(gtx C, r image.Rectangle, axis layout.Axis, actions []int) {
	if r.Empty() {
		return
	}
	paint.FillShape(gtx.Ops, withAlpha(cSurface, 0x34), clip.UniformRRect(r, gtx.Dp(14)).Op(gtx.Ops))
	cell, size := scaled(gtx, 44.0/36).Dp(36), gtx.Dp(17)
	at := r.Min.Add(image.Pt(gtx.Dp(5)+(cell-size)/2, gtx.Dp(4)+(cell-size)/2))
	for _, id := range actions {
		if !(image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}).In(r) {
			break
		}
		t := op.Offset(at).Push(gtx.Ops)
		penDockGlyphs[id](gtx, size, withAlpha(cText, 0x3e))
		t.Pop()
		if axis == layout.Vertical {
			at.Y += cell
		} else {
			at.X += cell
		}
	}
}
