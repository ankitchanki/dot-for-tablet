package ui

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// Short messages ("Saved") slide in at the bottom right and then
// fade away. They take no input: writing carries on under them.

const (
	noticeIn  = 260 * time.Millisecond
	noticeOut = 220 * time.Millisecond
	toastFor  = 2500 * time.Millisecond
)

var (
	gDone = iconGlyph(icons.ActionCheckCircle)
	gInfo = iconGlyph(icons.ActionInfoOutline)
	gWarn = iconGlyph(icons.AlertErrorOutline)
)

// Opening or inserting a file already visibly changes the workspace.
// Tablet users do not need a success banner over that content.
func (a *App) notifyImportSuccess(msg string) {
	if !touchUI {
		a.notify(msg)
	}
}

// toastLook is a message's icon and colour, from how it begins.
func toastLook(msg string) (glyph, color.NRGBA) {
	for _, p := range []string{"Couldn't", "Can't", "Export failed", "A name can't", "A notebook called", "No ", "Nothing ", "Every chosen"} {
		if strings.HasPrefix(msg, p) {
			return gWarn, hueOrange
		}
	}
	for _, p := range []string{"Saved", "Exported", "Renamed", "Opened", "New ", "Page ", "Moved", "Copied"} {
		if strings.HasPrefix(msg, p) {
			return gDone, hueGreen
		}
	}
	return gInfo, cAccent
}

// inView is how much of a notice is in view (0–1), el after it came; it
// stays for hold once it's in.
func inView(el, hold time.Duration) float32 {
	if motionOff {
		return 1
	}
	switch {
	case el < noticeIn:
		return float32(ease(float64(max(0, el)) / float64(noticeIn)))
	case el < noticeIn+hold:
		return 1
	}
	return 1 - float32(ease(float64(el-noticeIn-hold)/float64(noticeOut)))
}

func (a *App) notices(gtx C) {
	edge := gtx.Dp(20)
	y := gtx.Constraints.Max.Y - edge
	if !a.home && !a.focus {
		y -= gtx.Dp(48) // clear of the zoom bar
	}
	place := func(k float32, w layout.Widget) {
		gc := gtx
		gc.Constraints = layout.Constraints{Max: image.Pt(max(0, min(gtx.Dp(360), gtx.Constraints.Max.X-2*edge)), gtx.Constraints.Max.Y)}
		m := recordWidget(gc, w)
		y -= m.dims.Size.Y
		t := offset(gtx, gtx.Constraints.Max.X-edge-m.dims.Size.X+int(float32(gtx.Dp(40))*(1-k)), y)
		o := paint.PushOpacity(gtx.Ops, k)
		m.call.Add(gtx.Ops)
		o.Pop()
		t.Pop()
	}

	came := a.toastUntil.Add(-toastFor)
	if el := gtx.Now.Sub(came); a.toast != "" && el < toastFor+noticeOut {
		k := inView(el, toastFor-noticeIn)
		if el < noticeIn || el > toastFor {
			gtx.Execute(op.InvalidateCmd{})
		} else {
			gtx.Execute(op.InvalidateCmd{At: a.toastUntil})
		}
		place(k, a.toastCard)
	}
}

// noticeCard puts w on a floating card.
func noticeCard(gtx C, w layout.Widget) D {
	gtx.Constraints.Min = image.Point{}
	m := recordWidget(gtx, w)
	r := image.Rectangle{Max: m.dims.Size}
	rad := gtx.Dp(12)
	softShadow(gtx, r, rad)
	paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(r, rad).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cBorder, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
	m.call.Add(gtx.Ops)
	return m.dims
}

func (a *App) toastCard(gtx C) D {
	g, col := toastLook(a.toast)
	return noticeCard(gtx, func(gtx C) D {
		return layout.Inset{Top: 11, Bottom: 11, Left: 13, Right: 16}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(18)
					g(gtx, sz, col)
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx C) D { return a.text(gtx, a.toast, cText, 13) }),
			)
		})
	})
}
