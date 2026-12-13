package ui

import (
	"context"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

const homePenPreviewDelay = 190 * time.Millisecond

type homePenPreview struct {
	note          *noteInfo
	since         time.Time
	pointer       pointer.ID
	at            image.Point
	visible, seen bool
	// A non-interactive, full-home input area gives a window-space position.
	positionTag            bool
	lastScroll             layout.Position
	sharpSeq               uint64
	sharpCancel            context.CancelFunc
	sharpTarget, sharpSize image.Point
	sharpImage             paint.ImageOp
	sharpLoading           bool
}

func (p *homePenPreview) cancelSharp() {
	if p.sharpCancel != nil {
		p.sharpCancel()
		p.sharpCancel = nil
	}
	p.sharpSeq++
	p.sharpTarget, p.sharpSize, p.sharpImage, p.sharpLoading = image.Point{}, image.Point{}, paint.ImageOp{}, false
}

func (p *homePenPreview) clear() {
	if p.note != nil || p.sharpCancel != nil {
		p.cancelSharp()
	}
	p.note, p.since = nil, time.Time{}
	p.visible, p.seen = false, false
}

func (a *App) homePenPreviewStart(gtx C) {
	if !tabletHomePenPreview {
		return
	}
	h := &a.homeUI
	p := &h.penPreview
	p.seen = false
	p.lastScroll = h.list.Position
	if !a.homePenPreviewAllowed() {
		p.clear()
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.positionTag, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Press | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		switch e.Kind {
		case pointer.Press:
			p.clear()
		case pointer.Cancel, pointer.Leave:
			if p.note != nil && (e.PointerID == p.pointer || e.Kind == pointer.Cancel && e.PointerID == 0) {
				p.clear()
			}
		case pointer.Enter, pointer.Move:
			if e.PenHover && e.Buttons == 0 {
				p.at = image.Pt(int(e.Position.X), int(e.Position.Y))
			}
		}
	}
}

func (a *App) homePenPreviewAllowed() bool {
	h := &a.homeUI
	return a.home && !a.homeLibraryPanelOpen() && a.homePage() == "notebooks" && !h.gallery && !h.saving && a.loading == "" &&
		h.renaming == nil && h.confirmDelete == nil && h.tagEdit.path == "" &&
		h.noteMenu.path == "" && !h.avatarMenu && !a.tourUI.on && !a.paletteUI.on
}

func (a *App) homePenPreviewCard(gtx C, n *noteInfo, size image.Point) {
	if !tabletHomePenPreview || !a.homePenPreviewAllowed() {
		return
	}
	p := &a.homeUI.penPreview
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &n.penPreviewTag, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			if e.PenHover && e.Buttons == 0 && (p.note != n || p.pointer != e.PointerID) {
				p.clear()
				p.note, p.pointer, p.since, p.visible = n, e.PointerID, gtx.Now, false
			}
		case pointer.Leave, pointer.Cancel:
			if p.note == n && (e.PointerID == p.pointer || e.Kind == pointer.Cancel && e.PointerID == 0) {
				p.clear()
			}
		}
	}
	if p.note == n {
		p.seen = true
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &n.penPreviewTag)
	area.Pop()
	pass.Pop()
}

func (a *App) homePenPreviewEnd(gtx C, blocked bool) {
	if !tabletHomePenPreview {
		return
	}
	p := &a.homeUI.penPreview
	if blocked || !a.homePenPreviewAllowed() {
		p.clear()
		return
	}
	size := gtx.Constraints.Max
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.positionTag)
	area.Pop()
	pass.Pop()
	if p.note == nil {
		return
	}
	p.visible = false
	if p.lastScroll != a.homeUI.list.Position || !p.seen || !p.at.In(image.Rectangle{Max: size}) {
		p.clear()
		return
	}
	if deadline := p.since.Add(homePenPreviewDelay); gtx.Now.Before(deadline) {
		gtx.Execute(op.InvalidateCmd{At: deadline})
		return
	}
	maxW, maxH := 344, 514
	if homePreviewIsPDF(p.note, p) {
		maxW, maxH = 410, 620
	}
	rect := homePenPreviewRect(size, p.at, gtx.Dp(10), gtx.Dp(24), gtx.Dp(unit.Dp(maxW)), gtx.Dp(unit.Dp(maxH)))
	if rect.Empty() {
		return
	}
	p.visible = true
	// Use the viewport's A4 budget rather than the current cursor-side
	// width, so moving within one card does not restart the raster.
	budget := fittedHoverPaper(image.Pt(min(gtx.Dp(unit.Dp(maxW-14)), size.X/2), min(gtx.Dp(unit.Dp(maxH-58)), size.Y*82/100)), f32.Point{})
	a.requestSharpHomePreview(gtx, p.note, budget)
	a.drawHomePenPreview(gtx, p.note, rect)
}

func homePenPreviewRect(window, pos image.Point, edge, gap, maxWidth, maxHeight int) image.Rectangle {
	right, left := window.X-edge-pos.X-gap, pos.X-gap-edge
	w := min(maxWidth, window.X*51/100, max(right, left))
	h := min(maxHeight, window.Y*82/100, window.Y-2*edge)
	if w < 4*gap || h < 4*gap {
		return image.Rectangle{}
	}
	x := pos.X + gap
	if w > right {
		x = pos.X - gap - w
	}
	y := max(edge, min(pos.Y-h/2, window.Y-h-edge))
	return image.Rect(x, y, x+w, y+h)
}

// Paint only; the content card still owns tap and long-press.
func (a *App) drawHomePenPreview(gtx C, n *noteInfo, area image.Rectangle) {
	p := &a.homeUI.penPreview
	isPDF := homePreviewIsPDF(n, p)
	ready := p.sharpSize.X > 0 && p.sharpSize.Y > 0
	sz := p.sharpSize
	if !ready {
		sz = n.thumbSize
	}
	pad, footer := gtx.Dp(5), gtx.Dp(35)
	frame, pic := hoverSizedCard(gtx, area, f32.Pt(float32(sz.X), float32(sz.Y)), pad, 0, footer)
	if frame.Empty() {
		return
	}
	x := area.Min.X
	if area.Max.X < p.at.X {
		x = area.Max.X - frame.Dx()
	}
	y := area.Min.Y + (area.Dy()-frame.Dy())/2
	defer offset(gtx, x, y).Pop()
	hoverPaperFrame(gtx, frame)
	cl := hoverPaper(gtx, pic)
	switch {
	case ready:
		paintHoverRaster(gtx, pic, p.sharpImage, sz)
	case isPDF && sz.X > 0 && sz.Y > 0:
		// Fill the paper with the cached full page immediately. The sharp
		// raster replaces it, without a tiny inset or an empty white flash.
		paintHoverRaster(gtx, pic, n.thumb, sz)
	case p.sharpLoading:
		t := offset(gtx, pic.Min.X, pic.Min.Y)
		g := gtx
		g.Constraints = layout.Exact(pic.Size())
		layout.Center.Layout(g, func(g C) D {
			z := gtx.Dp(23)
			gPages(g, z, rgb(0x756c60))
			return D{Size: image.Pt(z, z)}
		})
		t.Pop()
	case sz.X > 0 && sz.Y > 0:
		// If no high-resolution source was available, show the real
		// thumbnail only at its native scale instead of magnifying it.
		fallback := pic
		fallback.Max = fallback.Min.Add(image.Pt(min(pic.Dx(), sz.X), min(pic.Dy(), sz.Y)))
		fallback = fallback.Add(pic.Size().Sub(fallback.Size()).Div(2))
		paintHoverRaster(gtx, fallback, n.thumb, sz)
	default:
		t := offset(gtx, pic.Min.X, pic.Min.Y)
		g := gtx
		g.Constraints = layout.Exact(pic.Size())
		layout.Center.Layout(g, func(g C) D {
			z := gtx.Dp(23)
			gPages(g, z, rgb(0x756c60))
			return D{Size: image.Pt(z, z)}
		})
		t.Pop()
	}
	cl.Pop()
	t := offset(gtx, pad+gtx.Dp(2), pic.Max.Y+gtx.Dp(4))
	defer t.Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(0, pic.Dx()-gtx.Dp(4)), footer)}
	title := material.Body2(a.th, n.name)
	title.Color, title.MaxLines, title.TextSize = rgb(0x26231f), 1, unit.Sp(12)
	kind := noteKind(n)
	if kind == "" {
		kind = "Notebook"
	}
	if n.pages == 1 {
		kind += " · 1 page"
	} else if n.pages > 1 {
		kind += fmt.Sprintf(" · %d pages", n.pages)
	}
	if p.sharpLoading {
		kind += " · Rendering…"
	} else if !ready {
		kind += " · Open for detail"
	}
	meta := material.Body2(a.th, kind)
	meta.Color, meta.TextSize, meta.MaxLines = rgb(0x62594e), unit.Sp(10), 1
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(title.Layout), layout.Rigid(meta.Layout))
}

func homePreviewIsPDF(n *noteInfo, p *homePenPreview) bool {
	return n.pdf || strings.EqualFold(filepath.Ext(n.path), ".pdf")
}
