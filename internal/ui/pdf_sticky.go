package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/canvas"
	"dot/internal/document"
)

var gPDFSticky = iconGlyph(icons.EditorInsertComment)

const stickyEase = 145 * time.Millisecond
const stickyHoverDelay = 350 * time.Millisecond

type pdfStickyMarker struct {
	seen         uint64
	down, moved  bool
	pointer      pointer.ID
	hoverAt      time.Time
	start, delta f32.Point
}

type pdfStickyState struct {
	markers                           map[*document.RawElement]*pdfStickyMarker
	frame                             uint64
	note                              canvas.PDFSticky
	editor                            widget.Editor
	colors                            [len(document.StickyColorNames)]widget.Clickable
	done, trash, anchor, cancelAnchor widget.Clickable
	hover                             canvas.PDFSticky
	anchoring, anchorDown             bool
	anchorID                          pointer.ID
	anchorStart                       f32.Point
	show, deleting                    bool
	transition, dirtyAt               time.Time
}

func (a *App) startPDFSticky(gtx C) {
	a.finishPDFSticky(true)
	n := a.cv.AddPDFSticky()
	if n.Item == nil {
		a.notify("Open a PDF with a visible writing layer to add a sticky note.")
		return
	}
	a.openPDFSticky(gtx, n, true)
}

func (a *App) openPDFSticky(gtx C, n canvas.PDFSticky, focus bool) {
	s := &a.pdfSticky
	s.note, s.show, s.transition, s.deleting = n, true, gtx.Now, false
	s.dirtyAt = time.Time{}
	s.hover, s.anchoring = canvas.PDFSticky{}, false
	s.editor = widget.Editor{LineHeightScale: 1.12, MaxLen: 16 * 1024}
	s.editor.SetText(n.Item.Text())
	if focus {
		gtx.Execute(key.FocusCmd{Tag: &s.editor})
	}
	gtx.Execute(op.InvalidateCmd{})
}

// Apply a draft before notebook saves or navigation without changing the
// current view when autosave only wants a snapshot.
func (a *App) finishPDFSticky(close bool) {
	s := &a.pdfSticky
	if s.note.Item != nil && s.show && a.cv.PDFStickyStillPresent(s.note) {
		s.note = a.cv.ReplacePDFSticky(s.note, document.StickyPosition(s.note.Item, s.note.Page), document.StickyColorIndex(s.note.Item), s.editor.Text())
	}
	s.dirtyAt = time.Time{}
	if close {
		s.note, s.hover, s.show, s.deleting = canvas.PDFSticky{}, canvas.PDFSticky{}, false, false
		s.anchoring, s.anchorDown = false, false
	}
}

func (a *App) closePDFSticky(gtx C) {
	s := &a.pdfSticky
	a.finishPDFSticky(false)
	s.show, s.transition, s.deleting = false, gtx.Now, false
	s.anchoring, s.anchorDown = false, false
	if gtx.Source.Focused(&s.editor) {
		gtx.Execute(key.FocusCmd{})
	}
	gtx.Execute(op.InvalidateCmd{})
}

func (a *App) clearPDFStickyHover() {
	s := &a.pdfSticky
	s.hover = canvas.PDFSticky{}
	s.anchoring, s.anchorDown = false, false
	for _, m := range s.markers {
		m.hoverAt = time.Time{}
	}
}

func (a *App) pdfStickyView(gtx C) {
	if !touchUI {
		return
	}
	s := &a.pdfSticky
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	s.frame++
	s.hover = canvas.PDFSticky{}
	if a.keysOff {
		s.anchoring, s.anchorDown = false, false
	}
	_, _, moving := a.cv.PDFView()
	a.cv.VisitPDFStickies(func(n canvas.PDFSticky) { a.pdfStickyMarker(gtx, n, !moving && !a.keysOff) })
	for item, m := range s.markers {
		if m.seen != s.frame {
			delete(s.markers, item)
		}
	}
	if s.note.Item == nil || !a.cv.PDFStickyStillPresent(s.note) {
		s.note, s.show = canvas.PDFSticky{}, false
		s.anchoring, s.anchorDown = false, false
		if s.hover.Item != nil {
			a.pdfStickyHoverCard(gtx, s.hover)
		}
		return
	}
	if s.anchoring {
		a.pdfStickyAnchorInput(gtx)
		return
	}
	a.pdfStickyWordHighlight(gtx, s.note)
	a.pdfStickyCard(gtx)
}

func (a *App) pdfStickyMarker(gtx C, n canvas.PDFSticky, hoverOK bool) {
	s := &a.pdfSticky
	m := s.markers[n.Item]
	if m == nil {
		if s.markers == nil {
			s.markers = make(map[*document.RawElement]*pdfStickyMarker)
		}
		m = &pdfStickyMarker{}
		s.markers[n.Item] = m
	}
	m.seen = s.frame
	// Event coordinates must remain in the viewport's reference space while
	// the visual marker moves. The event tag therefore stays anchored to
	// the old position until Release commits one undoable move.
	at := image.Pt(int(n.Pixels.X), int(n.Pixels.Y))
	d := gtx.Dp(48)
	in := gtx.Dp(8)
	hit := image.Rectangle{Min: at.Sub(image.Pt(in, in)), Max: at.Add(image.Pt(d-in, d-in))}
	for {
		v, ok := gtx.Event(pointer.Filter{Target: m, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Move | pointer.Leave})
		if !ok {
			break
		}
		e := v.(pointer.Event)
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			if e.PenHover && hoverOK && !s.show && !m.down && m.hoverAt.IsZero() {
				m.hoverAt = gtx.Now.Add(stickyHoverDelay)
			}
		case pointer.Leave:
			m.hoverAt = time.Time{}
		case pointer.Press:
			m.hoverAt = time.Time{}
			if !m.down {
				m.down, m.moved, m.pointer, m.start, m.delta = true, false, e.PointerID, e.Position, f32.Point{}
			}
		case pointer.Drag:
			if m.down && m.pointer == e.PointerID {
				dp := e.Position.Sub(m.start)
				if m.moved || abs(dp.X)+abs(dp.Y) >= float32(gtx.Dp(5)) {
					m.moved, m.delta = true, dp
					gtx.Execute(pointer.GrabCmd{Tag: m, ID: e.PointerID})
				}
			}
		case pointer.Cancel:
			m.hoverAt = time.Time{}
			m.down, m.delta = false, f32.Point{}
		case pointer.Release:
			if !m.down || m.pointer != e.PointerID {
				continue
			}
			m.down = false
			same := s.note.Item == n.Item
			if m.moved {
				body := n.Item.Text()
				if same && s.show {
					body = s.editor.Text()
				}
				n = a.cv.ReplacePDFSticky(n, a.cv.PDFStickyDrag(n, m.delta), document.StickyColorIndex(n.Item), body)
				if same {
					s.note = n
				}
				at = image.Pt(int(n.Pixels.X), int(n.Pixels.Y))
			} else if same && s.show {
				a.closePDFSticky(gtx)
			} else {
				a.finishPDFSticky(true)
				a.openPDFSticky(gtx, n, false)
			}
			m.delta = f32.Point{}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if !hit.Overlaps(image.Rectangle{Max: gtx.Constraints.Max}) && !m.down {
		return
	}
	if !hoverOK || s.show || m.down {
		m.hoverAt = time.Time{}
	} else if !m.hoverAt.IsZero() && hit.Overlaps(image.Rectangle{Max: gtx.Constraints.Max}) {
		if gtx.Now.Before(m.hoverAt) {
			gtx.Execute(op.InvalidateCmd{At: m.hoverAt})
		} else {
			s.hover = n
		}
	}
	if hit.Overlaps(image.Rectangle{Max: gtx.Constraints.Max}) {
		b := clip.Rect(hit).Push(gtx.Ops)
		event.Op(gtx.Ops, m)
		semantic.Button.Add(gtx.Ops)
		desc := "Sticky note. Hover to preview, tap to edit, drag to move."
		if word, _ := document.StickyWord(n.Item); word != "" {
			desc = "Sticky note linked to " + word + ". Hover to preview, tap to edit, drag to move."
		}
		semantic.DescriptionOp(desc).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		b.Pop()
	}
	if m.down && m.moved {
		pos := a.cv.PDFStickyScreen(n, a.cv.PDFStickyDrag(n, m.delta))
		at = image.Pt(int(pos.X), int(pos.Y))
	}
	if word, _ := document.StickyWord(n.Item); word != "" {
		a.pdfStickyMarkerLabel(gtx, at, word)
	}
	defer op.Offset(at).Push(gtx.Ops).Pop()
	box := image.Rectangle{Max: image.Pt(gtx.Dp(32), gtx.Dp(32))}
	paint.FillShape(gtx.Ops, color.NRGBA{0x22, 0x1c, 0x15, 0x26}, clip.UniformRRect(box.Add(image.Pt(0, gtx.Dp(2))), gtx.Dp(8)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, document.StickyColor(document.StickyColorIndex(n.Item)), clip.UniformRRect(box, gtx.Dp(8)).Op(gtx.Ops))
	gat := op.Offset(image.Pt(gtx.Dp(6), gtx.Dp(6))).Push(gtx.Ops)
	gPDFSticky(gtx, gtx.Dp(20), color.NRGBA{0x35, 0x28, 0x13, 0xff})
	gat.Pop()
}

func (a *App) pdfStickyCard(gtx C) {
	s := &a.pdfSticky
	phase := stickyProgress(s.transition, gtx.Now, motionOff)
	if !s.show && phase >= 1 {
		s.note = canvas.PDFSticky{}
		return
	}
	if phase < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}
	offsetY := (1 - smooth(phase)) * float32(gtx.Dp(8))
	if !s.show {
		offsetY = smooth(phase) * float32(gtx.Dp(8))
	}
	anchor := a.cv.PDFStickyScreen(s.note, document.StickyPosition(s.note.Item, s.note.Page))
	bounds := stickyCardBounds(gtx, anchor, int(offsetY))
	if bounds.Empty() {
		return // wait for the keyboard/short pane to leave room
	}
	defer op.Offset(bounds.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(bounds.Size())
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	if phase < 1 {
		fade := smooth(phase)
		if !s.show {
			fade = 1 - fade
		}
		defer paint.PushOpacity(gtx.Ops, fade).Pop()
	}
	rect := image.Rectangle{Max: gtx.Constraints.Max}
	radius := gtx.Dp(13)
	surface(gtx, rect, radius)
	// A restrained paper tint uses the note color without sacrificing the
	// current theme's text contrast or the contrast of its five swatches.
	tint := document.StickyColor(document.StickyColorIndex(s.note.Item))
	paint.FillShape(gtx.Ops, faded(tint, .10), clip.UniformRRect(rect.Inset(1), radius-1).Op(gtx.Ops))
	if !s.show {
		layout.UniformInset(12).Layout(gtx, func(gtx C) D {
			label := material.Body1(a.th, "Sticky note")
			return label.Layout(gtx)
		})
		return // no editor or tool input while closing
	}
	// Give the last IME edit (including one delivered with the Done tap)
	// to the editor before any of these actions commit its draft.
	for {
		e, ok := s.editor.Update(gtx)
		if !ok {
			break
		}
		if _, changed := e.(widget.ChangeEvent); changed {
			s.dirtyAt = gtx.Now.Add(850 * time.Millisecond)
		}
	}
	block(gtx, rect, radius) // card gaps do not pass pen contact through to the PDF
	if s.done.Clicked(gtx) {
		a.closePDFSticky(gtx)
		// Prioritize the dirty notebook on the next frame. The normal
		// ordered autosave path handles I/O without blocking this tap.
		if a.doc.Dirty && a.pageNotesParent == nil {
			a.lastAutosave = time.Time{}
		}
		return
	}
	if s.anchor.Clicked(gtx) {
		a.finishPDFSticky(false)
		s.anchoring, s.anchorDown = true, false
		a.notify("Tap an exact word on this PDF page to link this note.")
		gtx.Execute(key.FocusCmd{})
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	if s.trash.Clicked(gtx) {
		if s.deleting {
			a.cv.DeletePDFSticky(s.note)
			s.note, s.show, s.deleting = canvas.PDFSticky{}, false, false
			gtx.Execute(key.FocusCmd{})
			gtx.Execute(op.InvalidateCmd{})
			return
		}
		s.deleting = true
	}
	idx := document.StickyColorIndex(s.note.Item)
	for i := range s.colors {
		if s.colors[i].Clicked(gtx) {
			s.note = a.cv.ReplacePDFSticky(s.note, document.StickyPosition(s.note.Item, s.note.Page), i, s.editor.Text())
			idx, s.deleting = i, false
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	layout.UniformInset(8).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return a.pdfStickyHeader(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				var swatches [len(document.StickyColorNames)]layout.FlexChild
				for i, name := range document.StickyColorNames {
					swatches[i] = layout.Rigid(func(gtx C) D {
						return s.colors[i].Layout(gtx, func(gtx C) D {
							semantic.DescriptionOp(name + " sticky color").Add(gtx.Ops)
							n := gtx.Dp(46)
							r := image.Rect(0, 0, n, n)
							ring := r.Inset(gtx.Dp(9))
							if i == idx {
								paint.FillShape(gtx.Ops, cText, clip.Ellipse(ring).Op(gtx.Ops))
							}
							paint.FillShape(gtx.Ops, document.StickyColor(i), clip.Ellipse(ring.Inset(gtx.Dp(3))).Op(gtx.Ops))
							return D{Size: r.Max}
						})
					})
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, swatches[:]...)
			}),
			layout.Flexed(1, func(gtx C) D {
				edit := material.Editor(a.th, &s.editor, "Write a note…")
				edit.TextSize, edit.Color, edit.HintColor = 15, cText, cMuted
				if !s.dirtyAt.IsZero() {
					if !gtx.Now.Before(s.dirtyAt) {
						a.finishPDFSticky(false)
					} else {
						gtx.Execute(op.InvalidateCmd{At: s.dirtyAt})
					}
				}
				return layout.UniformInset(6).Layout(gtx, edit.Layout)
			}),
		)
	})
}

// Exact header slots prevent the longest label from taking any of Done's
// hit target. Narrow panes shorten the link visually, not in accessibility.
func (a *App) pdfStickyHeader(gtx C) D {
	s := &a.pdfSticky
	width := gtx.Constraints.Max.X
	trashW, doneW := gtx.Dp(38), gtx.Dp(56)
	linkW := min(gtx.Dp(124), max(0, (width-trashW-doneW)*3/5))
	titleW := max(0, width-trashW-doneW-linkW)
	height := gtx.Dp(36)
	label := "Sticky note"
	if word, _ := document.StickyWord(s.note.Item); word != "" {
		label = word
	}
	if s.deleting {
		label = "Delete this note?"
	}
	link := "Link exact PDF word"
	if linkW < gtx.Sp(120) {
		link = "Link word"
	}
	slot := func(w int, fn func(C) D) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(w, height))
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			fn(gtx)
			return D{Size: gtx.Constraints.Max}
		})
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		slot(titleW, func(gtx C) D {
			return layout.W.Layout(gtx, func(gtx C) D {
				semantic.DescriptionOp(label).Add(gtx.Ops)
				title := material.Body1(a.th, label)
				title.MaxLines, title.TextSize, title.Color = 1, 14, cText
				return title.Layout(gtx)
			})
		}),
		slot(linkW, func(gtx C) D {
			return a.pdfStickyHeaderButton(gtx, &s.anchor, link, "Link exact PDF word", false)
		}),
		slot(trashW, func(gtx C) D {
			tip := "Delete note"
			if s.deleting {
				tip = "Confirm deletion"
			}
			return a.iconBtnFeedback(gtx, &s.trash, gDelete, s.deleting, tip, false)
		}),
		slot(doneW, func(gtx C) D {
			return a.pdfStickyHeaderButton(gtx, &s.done, "Done", "Done", true)
		}),
	)
}

func (a *App) pdfStickyHeaderButton(gtx C, btn *widget.Clickable, label, description string, primary bool) D {
	return btn.Layout(gtx, func(gtx C) D {
		semantic.DescriptionOp(description).Add(gtx.Ops)
		rect := image.Rectangle{Max: gtx.Constraints.Max}.Inset(gtx.Dp(2))
		bg, fg := buttonBG, cText
		if primary {
			bg, fg = cAccent, cWhite
		}
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(rect, gtx.Dp(7)).Op(gtx.Ops))
		layout.Center.Layout(gtx, func(gtx C) D {
			title := material.Body2(a.th, label)
			title.MaxLines, title.TextSize, title.Color, title.Alignment = 1, 12, fg, text.Middle
			return title.Layout(gtx)
		})
		// Keep the entire slot tappable, even at increased font scale.
		return D{Size: gtx.Constraints.Max}
	})
}

// Normal panes keep the note clear of the top tools and bottom navigation.
// A short split pane reduces the gap before reducing the editable area.
func stickyCardBounds(gtx C, anchor f32.Point, slide int) image.Rectangle {
	size := gtx.Constraints.Max
	space, minH := gtx.Dp(12), gtx.Dp(134)
	reserve := max(space, min(gtx.Dp(64), (size.Y-minH)/2))
	w := min(gtx.Dp(356), size.X-2*space)
	h := min(gtx.Dp(235), size.Y-2*reserve)
	if w < gtx.Dp(250) || h < minH {
		return image.Rectangle{}
	}
	x := int(anchor.X) + gtx.Dp(44)
	if x+w+space > size.X {
		x = int(anchor.X) - w - space
	}
	x = max(space, min(x, size.X-w-space))
	y := max(reserve, min(int(anchor.Y)+slide, size.Y-reserve-h))
	return image.Rect(x, y, x+w, y+h)
}

func stickyProgress(start, now time.Time, reduced bool) float32 {
	if reduced || start.IsZero() {
		return 1
	}
	return min(1, max(0, float32(now.Sub(start))/float32(stickyEase)))
}
