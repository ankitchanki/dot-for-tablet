package canvas

import (
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"

	"dot/internal/document"
	"dot/internal/input"
)

// Only render a temporary endpoint. Keep live.Points, the ink engine, and
// the actual pointer event stream strictly untouched.
func predictedInkTail(s *document.Stroke, rawDelta f32.Point, scale, maxPixels, width float32) ([2]f32.Point, bool) {
	if s == nil || len(s.Points) == 0 || s.Tool != document.ToolPen ||
		s.Color.A != 255 || s.Rainbow || s.Glitter || s.Sketch || s.Style != "" ||
		scale <= 0 || width <= 0 {
		return [2]f32.Point{}, false
	}
	d := math.Hypot(float64(rawDelta.X), float64(rawDelta.Y))
	if !(d >= 0.5 && d <= float64(maxPixels)) {
		return [2]f32.Point{}, false
	}
	p := s.Points[len(s.Points)-1]
	return [2]f32.Point{p, p.Add(rawDelta.Mul(1 / scale))}, true
}

func (c *Canvas) drawPredictedInk(gtx layout.Context) {
	if c.gesture != gInk || !c.inkPreviewEligible || c.snapped || c.zoom != nil {
		return
	}
	delta, expiry, ok := input.TabletInkPrediction(c.inkPreviewID, c.inkT, gtx.Now)
	if !ok {
		return
	}
	s := c.live
	width := s.Width
	if n := len(s.Widths); n > 0 {
		width = s.Widths[n-1]
	}
	points, ok := predictedInkTail(s, delta, c.scale, float32(gtx.Dp(24)), width)
	if !ok {
		return
	}
	tail := document.Stroke{Tool: document.ToolPen, Color: s.Color, Width: width, Points: points[:]}
	DrawStroke(gtx.Ops, &tail)
	gtx.Execute(op.InvalidateCmd{At: expiry})
}
