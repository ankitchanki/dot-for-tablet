package ui

import (
	"fmt"
	"image"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/document"
)

type pagesPopupState struct {
	anchor, panel, preview, actionsRail image.Rectangle
	drawing                             bool
	sharp                               readerSharpPeek
	hover                               *widget.Clickable
	hoverIndex                          int
	sample                              int
}

func (s *pagesPopupState) begin() {
	s.anchor, s.panel, s.preview, s.actionsRail = image.Rectangle{}, image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	s.sample = -1
}

// In all tablet action strips Pages is the first button. The compact
// reader splits the back/title group off, leaving Pages and More at right.
func pagesButtonRect(gtx C, group image.Rectangle, compact bool) image.Rectangle {
	if group.Empty() {
		return image.Rectangle{}
	}
	d := gtx.Dp(36)
	x := group.Min.X + gtx.Dp(6)
	if compact {
		x = group.Max.X - gtx.Dp(6) - 2*d
	}
	y := group.Min.Y + gtx.Dp(4)
	return image.Rect(x, y, x+d, y+d)
}

func (s *pagesPopupState) thumbHover(gtx C, tag *widget.Clickable, i int, sz image.Point) {
	for {
		v, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		e := v.(pointer.Event)
		switch e.Kind {
		case pointer.Enter:
			// Android stylus hover is routed as Mouse; fingers scroll
			// without requesting the enlarged preview.
			if e.Source == pointer.Mouse {
				s.hover, s.hoverIndex = tag, i
			}
		case pointer.Leave, pointer.Cancel:
			if s.hover == tag {
				s.hover = nil
			}
		}
	}
	if s.hover == tag && s.hoverIndex == i {
		s.sample = i
	}
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: sz}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

func pagesPopupRect(gtx C, anchor, dock, rail image.Rectangle, pageCount int) image.Rectangle {
	b := (image.Rectangle{Max: gtx.Constraints.Max}).Inset(gtx.Dp(10))
	top := max(b.Min.Y, anchor.Max.Y+gtx.Dp(9))
	if !rail.Empty() {
		b.Max.X = min(b.Max.X, rail.Min.X-gtx.Dp(6))
	}
	gap := gtx.Dp(6)
	width := min(gtx.Dp(228), b.Dx())
	if b.Dx() < gtx.Dp(320) {
		width = min(width, gtx.Dp(152))
	}
	height := min(b.Max.Y-top, gtx.Dp(356), max(gtx.Dp(216), b.Dy()/2))
	if b.Dx() < gtx.Dp(226) {
		// In a narrow split the preview sits below, not beside the tray.
		height = min(height, (b.Max.Y-top)/2)
	}
	if pageCount == 1 {
		height = min(height, gtx.Dp(312))
	}
	if width < gtx.Dp(116) || height < gtx.Dp(100) {
		return image.Rectangle{}
	}
	x := max(b.Min.X, min(b.Max.X-width, (anchor.Min.X+anchor.Max.X-width)/2))
	r := image.Rect(x, top, x+width, top+height)
	if !dock.Empty() && r.Overlaps(dock.Inset(-gap)) {
		// A right-edge PenDock stays visible and usable. Shift the
		// dropdown only as far as needed, or fit it above a bottom rail.
		if lim := dock.Min.X - gap; dock.Dy() >= dock.Dx() && lim-b.Min.X >= gtx.Dp(116) && dock.Min.X >= r.Min.X {
			width = min(width, lim-b.Min.X)
			r.Min.X = min(r.Min.X, lim-width)
			r.Max.X = r.Min.X + width
		} else if y := dock.Min.Y - gap; y-r.Min.Y >= gtx.Dp(100) {
			r.Max.Y = y
		} else if x := dock.Max.X + gap; b.Max.X-x >= gtx.Dp(116) {
			r.Min.X, r.Max.X = x, min(b.Max.X, x+width)
		}
	}
	return r
}

func pagesPreviewRect(gtx C, panel, dock image.Rectangle) image.Rectangle {
	b := (image.Rectangle{Max: gtx.Constraints.Max}).Inset(gtx.Dp(10))
	gap := gtx.Dp(8)
	left := image.Rect(b.Min.X, panel.Min.Y, panel.Min.X-gap, min(b.Max.Y, panel.Min.Y+gtx.Dp(436)))
	if !dock.Empty() && left.Overlaps(dock.Inset(-gap)) {
		left.Min.X = dock.Max.X + gap
	}
	if left.Dx() >= gtx.Dp(108) && left.Dy() >= gtx.Dp(125) {
		left.Min.X = max(left.Min.X, left.Max.X-gtx.Dp(302))
		return left
	}
	below := image.Rect(panel.Min.X, panel.Max.Y+gap, panel.Max.X, min(b.Max.Y, panel.Max.Y+gap+gtx.Dp(436)))
	if !dock.Empty() && below.Overlaps(dock.Inset(-gap)) {
		return image.Rectangle{}
	}
	if below.Dx() >= gtx.Dp(108) && below.Dy() >= gtx.Dp(125) {
		return below
	}
	return image.Rectangle{}
}

func (a *App) tabletPagesPopup(gtx C, dock image.Rectangle) {
	s := &a.pagesPopup
	var requestSharp bool
	defer func() {
		if !requestSharp && s.sharp.page != nil {
			s.sharp.clear()
		}
	}()
	if a.focus || a.showMenu || !a.showPages || s.anchor.Empty() {
		s.hover = nil
		return
	}
	r := pagesPopupRect(gtx, s.anchor, dock, s.actionsRail, len(a.doc.Pages))
	if r.Empty() {
		s.hover = nil
		return
	}
	s.panel = r
	s.drawing = true
	func() {
		defer op.Offset(r.Min).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		a.pagesPanel(g)
	}()
	s.drawing = false
	i := s.sample
	if i < 0 || i >= len(a.doc.Pages) {
		s.hover = nil
		return
	}
	if v := pagesPreviewRect(gtx, r, dock); !v.Empty() {
		p := a.doc.Pages[i]
		requestSharp = p.Background.Type == "pdf" && p.Background.PDFPath != ""
		s.preview = a.drawPagePeek(gtx, v, i, requestSharp)
	}

}

// readerPagesPanel is the tablet tray. All actions share the existing
// notebook history/indexes; the tray owns no copy of the document.
func (a *App) readerPagesPanel(gtx C) D {
	maxSize := gtx.Constraints.Max
	defer clip.UniformRRect(image.Rectangle{Max: maxSize}, gtx.Dp(14)).Push(gtx.Ops).Pop()
	surface(gtx, image.Rectangle{Max: maxSize}, gtx.Dp(14))
	source := a.outlineSource()
	a.syncOutlineSource(source)
	if len(a.thumbClicks) != len(a.doc.Pages) {
		a.thumbClicks = make([]widget.Clickable, len(a.doc.Pages))
	}
	o, h, c := &a.pdfOutline, &a.pdfHighlights, &a.chapters
	if h.source != source || h.doc != a.doc {
		*h = pdfHighlightIndex{source: source, doc: a.doc}
	}
	if c.open.Clicked(gtx) {
		c.on, h.active, o.active = !c.on, false, false
		if !c.on {
			a.endChapterEdit(gtx)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	if source != "" && h.switcher.Clicked(gtx) {
		h.active, c.on, o.active = !h.active, false, false
		a.endChapterEdit(gtx)
		h.list.Position = layout.Position{}
		gtx.Execute(op.InvalidateCmd{})
	}
	if c.on || h.active {
		o.active = false
	}
	if h.active {
		a.requestPDFHighlights(source)
	}
	mode := fmt.Sprintf("PAGES · %d", len(a.doc.Pages))
	header := func(g C) D {
		return layout.Inset{Top: 5, Left: 11, Right: 5}.Layout(g, func(g C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(g,
				layout.Flexed(1, func(g C) D { return a.title(g, mode) }),
				layout.Rigid(func(g C) D { return a.readerPagesIcon(g, &a.addPage, gAdd, "Add page") }),
				layout.Rigid(func(g C) D { return a.readerPagesIcon(g, &a.closePages, gClose, "Close pages") }),
			)
		})
	}
	status := func(g C) D {
		if c.on || h.active {
			return D{}
		}
		if source != "" {
			return a.outlineHeader(g, source)
		}
		return layout.Inset{Left: 13, Bottom: 2}.Layout(g, func(g C) D {
			return a.text(g, "No embedded PDF outline", cMuted, 11)
		})
	}
	shortcut := func(g C) D {
		return layout.Inset{Left: 8, Right: 8, Top: 5, Bottom: 5}.Layout(g, func(g C) D {
			return layout.Flex{}.Layout(g,
				layout.Flexed(1, func(g C) D {
					return a.readerPagesShortcut(g, &c.open, readerChapterGlyph, "My chapters", "My\nchapters", c.on, true)
				}),
				layout.Rigid(layout.Spacer{Width: 3}.Layout),
				layout.Flexed(1, func(g C) D {
					return a.readerPagesShortcut(g, &h.switcher, readerHighlightGlyph, "Highlighted text", "Highlighted\ntext", h.active, source != "")
				}),
				layout.Rigid(layout.Spacer{Width: 3}.Layout),
				layout.Flexed(1, func(g C) D {
					return a.readerPagesShortcut(g, &a.recall.openPages, gRecall, "Revision cards", "Revision\ncards", false, true)
				}),
			)
		})
	}
	divider := func(g C) D {
		return layout.Inset{Left: 10, Right: 10}.Layout(g, func(g C) D {
			line := image.Rect(0, 0, g.Constraints.Max.X, 1)
			paint.FillShape(g.Ops, cBorder, clip.Rect(line).Op())
			return D{Size: line.Max}
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(header),
		layout.Rigid(status),
		layout.Rigid(divider),
		layout.Rigid(shortcut),
		layout.Rigid(divider),
		layout.Flexed(1, func(g C) D {
			switch {
			case c.on:
				return a.chapterList(g)
			case h.active && source != "":
				return a.pdfHighlightList(g)
			case o.active && len(o.entries) > 0:
				return material.List(a.th, &o.list).Layout(g, len(o.entries), a.outlineRow)
			default:
				a.thumbs.Axis = layout.Vertical
				return material.List(a.th, &a.thumbs).Layout(g, len(a.doc.Pages), a.thumb)
			}
		}),
	)
}

var readerChapterGlyph = iconGlyph(icons.ActionBookmarkBorder)
var readerHighlightGlyph = iconGlyph(icons.EditorBorderColor)

func (a *App) readerPagesShortcut(gtx C, b *widget.Clickable, icon glyph, label, display string, active, enabled bool) D {
	w, height := gtx.Constraints.Max.X, gtx.Dp(54)
	gtx.Constraints = layout.Exact(image.Pt(w, height))
	body := func(g C) D {
		semantic.Button.Add(g.Ops)
		semantic.DescriptionOp(label).Add(g.Ops)
		semantic.EnabledOp(enabled).Add(g.Ops)
		semantic.SelectedOp(active).Add(g.Ops)
		cl := clip.UniformRRect(image.Rect(0, 0, w, height), g.Dp(7))
		fg, fill := cText, cSurface
		if !enabled {
			fg = cMuted
		} else if active || b.Pressed() {
			fill = markBG
		} else if b.Hovered() {
			fill = cSurface2
		}
		paint.FillShape(g.Ops, fill, cl.Op(g.Ops))
		paint.FillShape(g.Ops, cBorder, clip.Stroke{Path: cl.Path(g.Ops), Width: 1}.Op())
		return layout.Center.Layout(g, func(g C) D {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(g,
				layout.Rigid(func(g C) D {
					z := g.Dp(17)
					icon(g, z, fg)
					return D{Size: image.Pt(z, z)}
				}),
				layout.Rigid(layout.Spacer{Height: 3}.Layout),
				layout.Rigid(func(g C) D {
					t := material.Body2(a.th, display)
					t.Color, t.TextSize, t.MaxLines = fg, unit.Sp(10), 2
					t.Alignment = text.Middle
					return t.Layout(g)
				}),
			)
		})
	}
	if !enabled {
		return body(gtx)
	}
	return b.Layout(gtx, body)
}

func (a *App) readerPagesIcon(gtx C, b *widget.Clickable, icon glyph, desc string) D {
	z := gtx.Dp(36)
	return b.Layout(gtx, func(g C) D {
		semantic.Button.Add(g.Ops)
		semantic.DescriptionOp(desc).Add(g.Ops)
		if b.Hovered() || b.Pressed() {
			paint.FillShape(g.Ops, cSurface2, clip.UniformRRect(image.Rect(0, 0, z, z), g.Dp(7)).Op(g.Ops))
		}
		isz := g.Dp(17)
		defer op.Offset(image.Pt((z-isz)/2, (z-isz)/2)).Push(g.Ops).Pop()
		icon(g, isz, cText)
		return D{Size: image.Pt(z, z)}
	})
}

// Shared with thumbnails so unbounded page previews still frame the ink.
func pageSampleArea(p *document.Page) document.Rect {
	if p.Infinite {
		if b, ok := p.ContentBounds(); ok {
			return b.Expand(36)
		}
		return document.Rect{Min: f32.Pt(p.Width/2-300, p.Height/2-400), Max: f32.Pt(p.Width/2+300, p.Height/2+400)}
	}
	return document.Rect{Max: f32.Pt(p.Width, p.Height)}
}

func (a *App) drawPagePeek(gtx C, r image.Rectangle, i int, sharp bool) image.Rectangle {
	p := a.doc.Pages[i]
	area := pageSampleArea(p)
	native := area.Max.Sub(area.Min)
	if native.X <= 0 || native.Y <= 0 {
		return image.Rectangle{}
	}
	pad, header := gtx.Dp(5), gtx.Dp(20)
	frame, paper := hoverSizedCard(gtx, r, native, pad, header, 0)
	if frame.Empty() {
		return image.Rectangle{}
	}
	// Beside the tray, attach to the adjacent edge instead of leaving a
	// variable-width gap when a landscape or narrow page is previewed.
	at := r.Min
	if r.Max.X < a.pagesPopup.panel.Min.X {
		at.X = r.Max.X - frame.Dx()
	} else {
		at.X += (r.Dx() - frame.Dx()) / 2
	}
	frame, paper = frame.Add(at), paper.Add(at)
	if sharp {
		a.requestReaderSharpPeek(gtx, p, paper.Size())
	}
	hoverPaperFrame(gtx, frame)
	func() {
		defer op.Offset(frame.Min.Add(image.Pt(pad+gtx.Dp(2), gtx.Dp(5)))).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(max(0, paper.Dx()-gtx.Dp(3)), header)}
		label := fmt.Sprintf("Page %d", i+1)
		if sharp && a.pagesPopup.sharp.loading {
			label += " · Rendering…"
		}
		a.text(g, label, rgb(0x62594e), 11)
	}()
	cl := hoverPaper(gtx, paper)
	defer cl.Pop()
	s := &a.pagesPopup.sharp
	if sharp && s.page == p && s.version == p.Version && s.size.X > 0 && s.size.Y > 0 {
		paintHoverRaster(gtx, paper, s.image, s.size)
		return frame
	}
	z := min(float32(paper.Dx())/native.X, float32(paper.Dy())/native.Y)
	defer op.Offset(paper.Min).Push(gtx.Ops).Pop()
	defer op.Affine(f32.AffineId().Offset(area.Min.Mul(-1)).Scale(f32.Point{}, f32.Pt(z, z))).Push(gtx.Ops).Pop()
	a.cv.PageOps(p).Add(gtx.Ops)
	return frame
}
