package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/marks"
)

const pageMarginDefault = 31

type pageMarginDrag struct {
	id            pointer.ID
	active        bool
	originalWidth int
}

// The margin shares the existing paired note, not the underlying PDF's
// page or coordinate system. A narrow device keeps the existing tab UI.
func pageMarginGeometry(gtx C, preference marks.PDFMargin) (left, gutter int) {
	w := gtx.Constraints.Max.X
	if !preference.Enabled || !splitWide(gtx) {
		return w / 2, 0
	}
	gutter = gtx.Dp(12)
	available := w - gutter
	width := preference.Width
	if width == 0 {
		width = pageMarginDefault
	}
	width = max(22, min(48, width))
	r := max(gtx.Dp(285), available*width/100)
	r = min(r, available*48/100)
	return available - r, gutter
}

func (a *App) storePageMargin() {
	s := &a.pageNotes
	if a.path != "" {
		// Write only once on a completed drag or mode toggle, not on every
		// drag sample. This also keeps simultaneous marks changes ordered.
		if err := marks.SetPDFMargin(a.path, s.margin); err != nil {
			a.notify("Couldn't remember this PDF's margin layout.")
		}
	}
}

func (a *App) updatePageMargin(gtx C, wide bool) {
	s := &a.pageNotes
	if s.marginPath != a.path {
		s.marginPath, s.margin = a.path, marks.PDFMargin{}
		if a.path != "" {
			s.margin = marks.Of(a.path).Margin
		}
		s.marginDrag = pageMarginDrag{}
	}
	click := s.marginButton.Clicked(gtx)
	if wide && click {
		s.margin.Enabled = !s.margin.Enabled
		s.marginDrag = pageMarginDrag{}
		a.storePageMargin()
	}
	d := &s.marginDrag
	if !wide || !s.margin.Enabled {
		if d.active {
			s.margin.Width = d.originalWidth
		}
		d.active = false
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: d, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		switch e.Kind {
		case pointer.Press:
			if !d.active && (e.Source == pointer.Touch || e.Buttons.Contain(pointer.ButtonPrimary)) {
				d.id, d.active, d.originalWidth = e.PointerID, true, s.margin.Width
				gtx.Execute(pointer.GrabCmd{Tag: d, ID: d.id})
			}
		case pointer.Drag:
			if d.active && d.id == e.PointerID {
				w := gtx.Constraints.Max.X - gtx.Dp(12)
				right := float32(w) - e.Position.X + float32(gtx.Dp(6))
				width := int(right*100/float32(w) + .5)
				minimum := max(22, (100*gtx.Dp(285)+w-1)/w)
				s.margin.Width = max(minimum, min(48, width))
			}
		case pointer.Release:
			if d.active && d.id == e.PointerID {
				d.active = false
				if s.margin.Width != d.originalWidth {
					a.storePageMargin()
				}
			}
		case pointer.Cancel:
			if d.active {
				s.margin.Width = d.originalWidth
				d.active = false
			}
		}
	}
}

func (a *App) drawPageMarginHandle(gtx C, r image.Rectangle) {
	d := &a.pageNotes.marginDrag
	paint.FillShape(gtx.Ops, cSurface, clip.Rect(r).Op())
	at := image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	grip := image.Rect(at.X-gtx.Dp(2), at.Y-gtx.Dp(22), at.X+gtx.Dp(2), at.Y+gtx.Dp(22))
	color := cMuted
	if d.active {
		color = cAccent
	}
	paint.FillShape(gtx.Ops, color, clip.UniformRRect(grip, gtx.Dp(2)).Op(gtx.Ops))
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, d)
	pointer.CursorColResize.Add(gtx.Ops)
	semantic.DescriptionOp("Drag to resize the writable margin").Add(gtx.Ops)
}
