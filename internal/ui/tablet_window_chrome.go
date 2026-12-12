package ui

import (
	"image"
	"image/color"

	"gioui.org/app"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"dot/internal/canvas"
)

type tabletWindowChrome struct{ top, bottom color.NRGBA }

func (a *App) windowChromeColors() (top, bottom color.NRGBA) {
	if a.pane != nil {
		return cSurface, canvas.DeskColor // shared tab strip
	}
	if a.home || a.homeUI.saving {
		return homeBG, homeBG
	}
	return canvas.DeskColor, canvas.DeskColor
}

// NewContext adds the physical inset offset. Paint only pixels outside its
// viewport (using that coordinate frame), with no input handlers.
func tabletInsetRects(e app.FrameEvent, visible image.Point) (top, left, right, bottom image.Rectangle) {
	x := e.Metric.Dp(e.Insets.Left)
	y := e.Metric.Dp(e.Insets.Top)
	width, height := e.Size.X-x, e.Size.Y-y
	top = image.Rect(-x, -y, width, 0)
	left = image.Rect(-x, 0, 0, visible.Y)
	right = image.Rect(visible.X, 0, width, visible.Y)
	bottom = image.Rect(-x, visible.Y, width, height)
	return
}

func (s *tabletWindowChrome) draw(w *app.Window, a *App, e app.FrameEvent, g C) {
	if !touchUI {
		return
	}
	topColor, bottomColor := a.windowChromeColors()
	if topColor != s.top || bottomColor != s.bottom {
		s.top, s.bottom = topColor, bottomColor
		// The Java tablet view uses status RGB only to determine icon
		// contrast, leaving its background transparent over the Go paint.
		w.Option(app.StatusColor(topColor), app.NavigationColor(bottomColor))
	}
	upper, left, right, lower := tabletInsetRects(e, g.Constraints.Max)
	for _, band := range []struct {
		r image.Rectangle
		c color.NRGBA
	}{
		{upper, topColor}, {left, bottomColor}, {right, bottomColor}, {lower, bottomColor},
	} {
		if !band.r.Empty() {
			paint.FillShape(g.Ops, band.c, clip.Rect(band.r).Op())
		}
	}
	// The full-height tablet Library rail continues under the bars. It
	// is a paint-only continuation: first-row controls stay in the safe area.
	if a.home && !a.homeUI.saving && a.pane == nil {
		railPx := e.Metric.Dp(unit.Dp(railW) * unit.Dp(uiScale) / 100)
		for _, r := range []image.Rectangle{upper, lower} {
			rail := r.Intersect(image.Rect(0, r.Min.Y, railPx, r.Max.Y))
			if !rail.Empty() {
				paint.FillShape(g.Ops, previewWell, clip.Rect(rail).Op())
			}
		}
	}
}
