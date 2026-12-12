package ui

import (
	"image"
	"image/color"

	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

type studyTargetPlacement struct {
	owner                    *document.Document
	source                   *document.Page
	sourceIndex              int
	marker                   f32.Point
	phrase                   studyPhrase
	target                   document.StudyLink
	w, h                     float32
	img                      paint.ImageOp
	size, drawn              image.Point
	tag                      byte
	point                    f32.Point
	exact                    bool
	confirm, usePage, cancel widget.Clickable
}

func (a *App) studyTargetPlacementView(g C) {
	s := &a.studyLinks
	p := &s.placement
	start := p.cancel.Clicked(g)
	save, page := p.confirm.Clicked(g), p.usePage.Clicked(g)
	if start {
		// Keep the draft so an incorrect destination can be corrected.
		s.placement = studyTargetPlacement{}
		return
	}
	if page || save && p.exact {
		link := p.target
		if save && p.exact {
			x, y := p.point.X, p.point.Y
			link.Anchor.Box = [4]float32{max(0, x-4), max(0, y-4), min(p.w, x+4), min(p.h, y+4)}
		}
		a.addStudyAnnotation(p.owner, p.source, p.sourceIndex, p.marker, p.phrase, link)
		s.placement = studyTargetPlacement{}
		s.composer = false
		return
	}
	block(g, image.Rectangle{Max: g.Constraints.Max}, 0)
	paint.FillShape(g.Ops, color.NRGBA{A: 98}, clip.Rect{Max: g.Constraints.Max}.Op())
	at(g, layout.Center, layout.Inset{Left: 8, Right: 8, Top: 8, Bottom: 8}, func(it C) D {
		it.Constraints.Min = image.Point{}
		it.Constraints.Max.X = min(it.Constraints.Max.X, it.Dp(400))
		return card(it, func(h C) D {
			title := "Tap the exact place to open"
			if p.size == (image.Point{}) {
				title = "Exact spot unavailable. You can link the whole page."
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(h,
				layout.Rigid(func(h C) D { return a.text(h, title, cText, 15) }),
				layout.Rigid(func(h C) D { return a.studyTargetPicture(h, p) }),
				layout.Rigid(func(h C) D {
					return layout.Flex{Spacing: layout.SpaceEvenly}.Layout(h,
						layout.Rigid(func(h C) D { return a.chip(h, &p.cancel, "Back", false) }),
						layout.Rigid(func(h C) D { return a.chip(h, &p.usePage, "Whole page", false) }),
						layout.Rigid(func(h C) D {
							if !p.exact {
								return D{}
							}
							return a.chip(h, &p.confirm, "Link spot", true)
						}),
					)
				}),
			)
		})
	})
}

func (a *App) studyTargetPicture(g C, p *studyTargetPlacement) D {
	if p.size == (image.Point{}) {
		return D{}
	}
	for {
		e, ok := g.Event(pointer.Filter{Target: &p.tag, Kinds: pointer.Press})
		if !ok {
			break
		}
		ev := e.(pointer.Event)
		if p.drawn.X > 0 && p.drawn.Y > 0 {
			p.point = f32.Pt(max(0, min(1, ev.Position.X/float32(p.drawn.X)))*p.w, max(0, min(1, ev.Position.Y/float32(p.drawn.Y)))*p.h)
			p.exact = true
			g.Execute(op.InvalidateCmd{})
		}
	}
	w, h := g.Constraints.Max.X, min(g.Constraints.Max.Y, g.Dp(420))
	scale := min(float32(w)/float32(p.size.X), float32(h)/float32(p.size.Y))
	if scale <= 0 {
		return D{}
	}
	sz := image.Pt(max(1, int(float32(p.size.X)*scale)), max(1, int(float32(p.size.Y)*scale)))
	p.drawn = sz
	g.Constraints = layout.Exact(sz)
	d := widget.Image{Src: p.img, Fit: widget.Fill}.Layout(g)
	c := clip.Rect{Max: sz}.Push(g.Ops)
	event.Op(g.Ops, &p.tag)
	pointer.CursorCrosshair.Add(g.Ops)
	if p.exact {
		x, y := int(p.point.X/p.w*float32(sz.X)), int(p.point.Y/p.h*float32(sz.Y))
		r := g.Dp(7)
		box := image.Rect(x-r, y-r, x+r, y+r)
		paint.FillShape(g.Ops, cAccent, clip.Ellipse(box).Op(g.Ops))
	}
	c.Pop()
	return d
}
