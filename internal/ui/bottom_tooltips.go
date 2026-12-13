package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// Make labels enter the pane rather than falling past an icon's outside
// edge. The toolbar communicates its pane-space bounds after laying out
// the controls; a local icon layout doesn't know its window position.
func tabletControlTooltipPosition(bar image.Rectangle, size image.Point, bounds image.Rectangle, gap int) image.Point {
	x := bar.Min.X + (bar.Dx()-size.X)/2
	y := bar.Min.Y - gap - size.Y
	if y < bounds.Min.Y {
		y = bar.Max.Y + gap
	}
	x = max(bounds.Min.X, min(x, bounds.Max.X-size.X))
	y = max(bounds.Min.Y, min(y, bounds.Max.Y-size.Y))
	return image.Pt(x, y)
}

func (a *App) tabletBottomTooltipTarget(hideTools image.Rectangle) (image.Rectangle, string) {
	if !touchUI || a.showMenu || a.focus || a.settingsUI.over || a.exportUI.on || a.tabletRenameOpen() {
		return image.Rectangle{}, ""
	}
	z, n := a.tourUI.zoom, a.tourUI.menu
	switch {
	case !hideTools.Empty() && a.tabletBottomHideHovered:
		return hideTools, "Hide drawing tools"
	case !z.Empty() && a.zoomOut.Hovered():
		return z, "Zoom out"
	case !z.Empty() && a.zoomIn.Hovered():
		return z, "Zoom in"
	case !z.Empty() && a.fit.Hovered():
		return z, "Fit width"
	case !n.Empty() && a.cornersBtn.Hovered():
		if a.cfg.KeepButtons {
			return n, "Hide controls"
		}
		return n, "Show controls"
	case !n.Empty() && a.pagePrev.Hovered():
		return n, "Previous page"
	case !n.Empty() && a.pageNext.Hovered():
		return n, "Next page"
	case !n.Empty() && a.addPage.Hovered():
		return n, "Add page"
	case !n.Empty() && a.menuBtn.Hovered():
		return n, "Menu"
	default:
		return image.Rectangle{}, ""
	}
}

func (a *App) tabletBottomTooltips(gtx C, hideTools image.Rectangle) {
	bar, label := a.tabletBottomTooltipTarget(hideTools)
	bounds := (image.Rectangle{Max: gtx.Constraints.Max}).Inset(gtx.Dp(4))
	if label == "" || bounds.Empty() {
		return
	}
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(min(gtx.Dp(156), bounds.Dx()), bounds.Dy())}
	text := material.Body2(a.th, label)
	text.Color, text.TextSize, text.MaxLines = darkPalette.text, unit.Sp(11), 1
	t := recordWidget(g, func(g C) D {
		return layout.Inset{Top: 4, Bottom: 4, Left: 7, Right: 7}.Layout(g, text.Layout)
	})
	d := op.Record(gtx.Ops)
	p := op.Offset(tabletControlTooltipPosition(bar, t.dims.Size, bounds, gtx.Dp(6))).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 12, G: 12, B: 16, A: 240},
		clip.UniformRRect(image.Rectangle{Max: t.dims.Size}, gtx.Dp(6)).Op(gtx.Ops))
	t.call.Add(gtx.Ops)
	p.Pop()
	op.Defer(gtx.Ops, d.Stop())
}
