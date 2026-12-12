package ui

import (
	"image"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/pdf"
)

func (a *App) pdfStickyMarkerLabel(gtx C, at image.Point, word string) {
	space, maxW := gtx.Dp(5), gtx.Dp(125)
	x := at.X + gtx.Dp(34)
	if x+maxW > gtx.Constraints.Max.X {
		x = max(space, at.X-maxW-space)
	}
	defer op.Offset(image.Pt(x, at.Y+gtx.Dp(4))).Push(gtx.Ops).Pop()
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = min(maxW, gtx.Constraints.Max.X-x)
	if gtx.Constraints.Max.X <= 0 {
		return
	}
	pill(gtx, func(gtx C) D {
		l := material.Body2(a.th, word)
		l.TextSize, l.Color, l.MaxLines = 11, cText, 1
		return l.Layout(gtx)
	})
}

func (a *App) pdfStickyWordHighlight(gtx C, note canvas.PDFSticky) {
	word, b := document.StickyWord(note.Item)
	if word == "" {
		return
	}
	lo, hi := a.cv.PDFStickyScreen(note, b.Min), a.cv.PDFStickyScreen(note, b.Max)
	r := image.Rect(int(lo.X), int(lo.Y), int(hi.X)+1, int(hi.Y)+1)
	paint.FillShape(gtx.Ops, cAccent, clip.Rect(image.Rect(r.Min.X, r.Max.Y-2, r.Max.X, r.Max.Y)).Op())
}

func (a *App) pdfStickyHoverCard(gtx C, note canvas.PDFSticky) {
	a.pdfStickyWordHighlight(gtx, note)
	b := stickyCardBounds(gtx, note.Pixels, 0)
	if b.Empty() {
		return
	}
	defer op.Offset(b.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(b.Dx(), min(b.Dy(), gtx.Dp(168))))
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	surface(gtx, image.Rectangle{Max: gtx.Constraints.Max}, gtx.Dp(10))
	word, _ := document.StickyWord(note.Item)
	if word == "" {
		word = "Sticky note"
	}
	body := strings.TrimSpace(note.Item.Text())
	if body == "" {
		body = "No note text yet. Tap the marker to edit."
	}
	layout.UniformInset(12).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				l := material.Body2(a.th, word)
				l.MaxLines, l.Color = 1, cAccent
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D { return layout.Spacer{Height: 6}.Layout(gtx) }),
			layout.Flexed(1, func(gtx C) D {
				l := material.Body1(a.th, body)
				l.MaxLines, l.Color = 6, cText
				return l.Layout(gtx)
			}),
		)
	})
}

// The temporary capture sits above the canvas. It doesn't write/pan while
// the user picks a word; Escape or tapping outside the page cancels.
func (a *App) pdfStickyAnchorInput(gtx C) {
	s := &a.pdfSticky
	_, escape := gtx.Event(key.Filter{Optional: key.ModShortcut, Name: key.NameEscape})
	if escape || s.cancelAnchor.Clicked(gtx) {
		s.anchoring, s.anchorDown = false, false
		a.toast = ""
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.anchoring, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		switch e.Kind {
		case pointer.Press:
			s.anchorDown, s.anchorID, s.anchorStart = true, e.PointerID, e.Position
		case pointer.Cancel:
			s.anchorDown = false
		case pointer.Release:
			if !s.anchorDown || s.anchorID != e.PointerID {
				continue
			}
			s.anchoring, s.anchorDown = false, false
			if d := e.Position.Sub(s.anchorStart); abs(d.X)+abs(d.Y) <= float32(gtx.Dp(12)) {
				a.anchorStickyWord(s.note, e.Position)
			}
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &s.anchoring)
	pointer.CursorCrosshair.Add(gtx.Ops)
	if gtx.Constraints.Max.X >= gtx.Dp(100) && gtx.Constraints.Max.Y >= gtx.Dp(180) {
		p := op.Offset(image.Pt(gtx.Constraints.Max.X-gtx.Dp(95), gtx.Dp(76))).Push(gtx.Ops)
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(82), gtx.Dp(40)))
		btn := material.Button(a.th, &s.cancelAnchor, "Cancel")
		btn.Background, btn.Color = cSurface, cText
		btn.Layout(gtx)
		p.Pop()
	}
}

func (a *App) anchorStickyWord(note canvas.PDFSticky, screen f32.Point) {
	pt, ok := a.cv.StudyPoint(note.Page, screen)
	if !ok || note.Page.Background.PDFPath == "" {
		a.notify("Choose a printed word on the sticky note’s PDF page.")
		return
	}
	bg, doc := note.Page.Background, a.doc
	a.async(func() func() {
		word, b, err := pdf.WordAt(bg.PDFPath, bg.PDFPage, pt.X, pt.Y)
		return func() {
			s := &a.pdfSticky
			if a.doc != doc || !s.show || s.note.Item != note.Item || !a.cv.PDFStickyStillPresent(note) {
				return
			}
			if err != nil || word == "" {
				a.notify("No selectable word there. Scans can still use unlinked sticky notes.")
				return
			}
			s.note = a.cv.AnchorPDFSticky(note, word, document.Rect{Min: f32.Pt(b[0], b[1]), Max: f32.Pt(b[2], b[3])})
			a.toast = ""
		}
	})
}
