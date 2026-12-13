//go:build android || tabletpreview

package ui

import (
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"
)

func (a *App) penDockTyping(gtx C) bool {
	w := &a.penDock.wheel
	return w.open && w.picker != nil && gtx.Source.Focused(&w.picker.hex)
}

// dockColorPicker is the app's existing HSV/brightness/hex picker. The
// separate draft leaves the actual nib untouched until Apply.
func (a *App) dockColorPicker(gtx C, w *penDockWheel) {
	cp := w.picker
	close := func() {
		gtx.Execute(key.FocusCmd{})
		w.picker = nil
	}
	if w.pickerCancel.Clicked(gtx) || w.pickerOutside.Clicked(gtx) {
		close()
		return
	}
	if w.pickerApply.Clicked(gtx) {
		c, ok := parseHex(cp.hex.Text())
		if !ok {
			a.notify("Use a color in #RRGGBB format.")
			return
		}
		a.applyToolColor(c, true)
		a.dockRememberPen()
		a.dockSaveWritingPreference("pendock.select.custom_color")
		w.colorCount = 0
		w.arcs[w.detailsLayer()].offset = float64(len(a.cfg.PenDockColorPins))
		close()
		return
	}

	full := gtx.Constraints.Max
	w.pickerOutside.Layout(gtx, func(g C) D {
		paint.FillShape(g.Ops, color.NRGBA{A: 0x52}, clip.Rect{Max: full}.Op())
		return D{Size: full}
	})
	width, height := min(gtx.Dp(306), full.X-gtx.Dp(16)), full.Y-gtx.Dp(12)
	if width < gtx.Dp(130) || height < gtx.Dp(140) {
		close()
		return
	}
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	box := recordWidget(g, func(g C) D {
		return layout.UniformInset(8).Layout(g, func(g C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(g,
				layout.Rigid(func(g C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(g,
						layout.Flexed(1, func(g C) D {
							label := material.Body2(a.th, "Custom color")
							label.Color, label.MaxLines = cText, 1
							return label.Layout(g)
						}),
						layout.Rigid(func(g C) D { return a.iconBtnFeedback(g, &w.pickerCancel, gClose, false, "Cancel custom color", false) }),
						layout.Rigid(func(g C) D { return a.iconBtnFeedback(g, &w.pickerApply, gDone, true, "Apply custom color", false) }),
					)
				}),
				layout.Rigid(func(g C) D {
					// Keep the wheel above its slider/hex row in short
					// panes (and when Android's keyboard is visible).
					d := cp.layoutWheel(g, a.th, min(g.Dp(200), max(g.Dp(38), g.Constraints.Max.Y-g.Dp(76))))
					if cp.Changed && cp.hex.Text() != hexString(cp.Color()) {
						cp.hex.SetText(hexString(cp.Color()))
					}
					return d
				}),
			)
		})
	})
	defer offset(gtx, (full.X-box.dims.Size.X)/2, (full.Y-box.dims.Size.Y)/2).Pop()
	surface(gtx, image.Rectangle{Max: box.dims.Size}, gtx.Dp(14))
	box.call.Add(gtx.Ops)
}
