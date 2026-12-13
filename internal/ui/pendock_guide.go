//go:build android || tabletpreview

package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// This is only a drawing: no notebook, tool, history or preference is changed.
type penDockGuideState struct {
	start                    time.Time
	step                     int
	replay, dismiss, outside widget.Clickable
}

var guideReplay = iconGlyph(icons.AVReplay)

var penDockSteps = [...]string{
	"Tap the three dots to open PenDock. Drag its grip to change sides.",
	"Tap Pen, then choose a nib to open its size, pattern and color.",
	"Swipe an arc to browse. Color opens swatches and a custom picker.",
	"Choose Eraser to remove ink.",
	"Undo restores the erased stroke.",
	"Redo applies the erasure again.",
	"Tap minus to collapse. Tap the dots to reopen.",
}

const penDockBeat = 1600 * time.Millisecond

// Run once. With animations off the same guide is stepped through by hand.
func (s *penDockGuideState) phase(now time.Time, reduced bool) (int, float32, bool) {
	if reduced {
		if s.step == 0 {
			return 0, 0, false
		}
		return s.step, 1, false
	}
	if s.start.IsZero() {
		s.start = now
	}
	elapsed := max(0, now.Sub(s.start))
	if elapsed >= time.Duration(len(penDockSteps))*penDockBeat {
		return len(penDockSteps) - 1, 1, false
	}
	return int(elapsed / penDockBeat), float32(elapsed%penDockBeat) / float32(penDockBeat), true
}

// penDockGuide is the same preview over both Settings surfaces. Buttons stay
// in the header so a short, split-screen window can always close the guide.
func (a *App) penDockGuide(gtx C) {
	p := &a.penDock
	if !p.guide {
		return
	}
	s := &p.penDockGuideState
	if s.dismiss.Clicked(gtx) || s.outside.Clicked(gtx) {
		p.guide = false
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	if s.replay.Clicked(gtx) {
		s.start = gtx.Now
		if motionOff {
			s.step = (s.step + 1) % len(penDockSteps)
		}
	}
	step, frac, play := s.phase(gtx.Now, motionOff)
	if play {
		gtx.Execute(op.InvalidateCmd{}) // next display frame only while playing
	}
	full := gtx.Constraints.Max
	s.outside.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{A: uint8(0x80 * (1 - max(a.guideShift, -a.guideShift)))}, clip.Rect{Max: full}.Op())
		return D{Size: full}
	})
	w, h := min(full.X-gtx.Dp(20), gtx.Dp(430)), min(full.Y-gtx.Dp(20), gtx.Dp(345))
	if w <= 0 || h <= 0 {
		return
	}
	defer offset(gtx, (full.X-w)/2+int(float32(full.X)*a.guideShift*0.7), (full.Y-h)/2).Pop()
	r := image.Rect(0, 0, w, h)
	surface(gtx, r, gtx.Dp(18))
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Max)
	layout.UniformInset(14).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						l := material.Body1(a.th, "PenDock")
						l.TextSize, l.Color, l.Font.Weight, l.MaxLines = unit.Sp(19), cText, font.SemiBold, 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						label, icon := "Replay", guideReplay
						if motionOff && step < len(penDockSteps)-1 {
							label, icon = "Next", gRight
						}
						return a.flatButton(gtx, &s.replay, icon, label, false)
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &s.dismiss, gClose, false, "Close preview") }),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 10}.Layout),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.Y = min(gtx.Constraints.Max.Y, gtx.Sp(40))
					return a.text(gtx, penDockSteps[step], cText, 14)
				})
			}),
			layout.Flexed(1, func(gtx C) D {
				a.penDockScene(gtx, step, frac)
				return D{Size: gtx.Constraints.Max}
			}),
			layout.Rigid(layout.Spacer{Height: 12}.Layout),
			layout.Rigid(func(gtx C) D {
				sz := image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(3)))
				for i := range penDockSteps {
					rc := image.Rect(i*sz.X/len(penDockSteps), 0, (i+1)*sz.X/len(penDockSteps)-gtx.Dp(4), sz.Y)
					col := cBorder
					if i <= step {
						col = cAccent
					}
					if !rc.Empty() {
						paint.FillShape(gtx.Ops, col, clip.UniformRRect(rc, sz.Y/2).Op(gtx.Ops))
					}
				}
				return D{Size: sz}
			}),
		)
	})
}

func (a *App) penDockScene(gtx C, step int, frac float32) {
	sz := gtx.Constraints.Max
	if sz.Y < gtx.Dp(40) || sz.X < gtx.Dp(100) {
		return
	}
	defer clip.UniformRRect(image.Rectangle{Max: sz}, gtx.Dp(12)).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, blend(cSurface2, cAccent, 0.035))
	// A miniature ruled page. Keep the ink path independent of the canvas.
	w, h := sz.X, sz.Y
	row := min(gtx.Dp(29), h/7)
	d := min(row*4/3, w/6)
	x, cy := gtx.Dp(12)+d/2, h/2
	left, right := x+d, w-gtx.Dp(18)
	y := h * 2 / 5
	for i := -2; i < 5; i++ {
		yy := y + i*row
		paint.FillShape(gtx.Ops, withAlpha(cMuted, 0x35), clip.Rect(image.Rect(0, yy, w, yy+1)).Op())
	}
	// The highlight survives Undo/Redo; only the check mark is erased.
	mark := smooth(clamp01((frac - 0.18) / 0.56))
	if step >= 2 {
		width := float32(right-left) * 0.73
		if step == 2 {
			width *= mark
		}
		if width > 1 {
			paint.FillShape(gtx.Ops, withAlpha(hueYellow, 0x99), clip.UniformRRect(image.Rect(left, y-row*2/3, left+int(width), y), 2).Op(gtx.Ops))
		}
	}
	for i, f := range []float32{0.7, 0.45, 0.59} {
		yy := y + i*row - row/3
		paint.FillShape(gtx.Ops, withAlpha(cText, 0x80), clip.UniformRRect(image.Rect(left, yy, left+int(float32(right-left)*f), yy+max(2, row/8)), row/16).Op(gtx.Ops))
	}
	ink := float32(1)
	switch step {
	case 0:
		ink = 0
	case 1, 4:
		ink = mark
	case 3, 5:
		ink = 1 - mark
	case 6:
		ink = 0
	}
	if ink > 0 {
		q := float32(min((right-left)/5, row*2))
		at := f32.Pt(float32(right)-q, float32(y+row))
		corner := at.Add(f32.Pt(q*0.32, q*0.3))
		tip := at.Add(f32.Pt(q, -q*0.46))
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(at)
		path.LineTo(at.Add(corner.Sub(at).Mul(min(1, ink*3))))
		if ink > 1.0/3 {
			path.LineTo(corner.Add(tip.Sub(corner).Mul((ink - 1.0/3) * 1.5)))
		}
		paint.FillShape(gtx.Ops, cAccent, clip.Stroke{Path: path.End(), Width: max(2, q/11)}.Op())
	}
	open := float32(1)
	if step == 0 {
		open = smooth(clamp01((frac - 0.64) * 3.2))
	}
	if step == 6 {
		open = 1 - smooth(clamp01((frac-0.18)*2.3))
	}
	height := d + int(open*float32(6*row+row/2-d))
	r := image.Rect(x-d/2, cy-height/2, x+(d+1)/2, cy+(height+1)/2)
	defer clip.UniformRRect(r, d/2).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, cSurface)
	if open < 0.16 {
		radius := max(1, d/19)
		for i := -1; i <= 1; i++ {
			cx := x + i*d/5
			paint.FillShape(gtx.Ops, cAccent, clip.Ellipse(image.Rect(cx-radius, cy-radius, cx+radius, cy+radius)).Op(gtx.Ops))
		}
		return
	}
	for i, g := range [...]glyph{gTabletPen, gTabletHighlight, gTabletEraser, gUndo, gRedo, gMinus} {
		y := cy + (2*i-5)*row/2
		colour := cText
		if i == step-1 {
			diam := row * 9 / 10
			paint.FillShape(gtx.Ops, cAccent, clip.UniformRRect(image.Rect(x-diam/2, y-diam/2, x+(diam+1)/2, y+(diam+1)/2), row/4).Op(gtx.Ops))
			colour = cWhite
		}
		icon := row * 3 / 5
		t := offset(gtx, x-icon/2, y-icon/2)
		g(gtx, icon, colour)
		t.Pop()
	}
}
