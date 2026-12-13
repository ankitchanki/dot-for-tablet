package canvas

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

const pdfPageTurnDuration = 240 * time.Millisecond

// pdfPageTurn tracks a short transition between two real sheets. It animates
// the existing document transform, never copying a page or raster.
type pdfPageTurn struct {
	start   time.Time
	from    float32
	page    int
	forward bool
	phase   float32
}

// StepPage uses the normal page-navigation endpoint. On tablet, explicit
// adjacent-page commands inside a PDF additionally animate the sheet seam.
func (c *Canvas) StepPage(direction int, now time.Time, reducedMotion bool) {
	if direction != -1 && direction != 1 {
		return
	}
	current := c.Current()
	if !c.pageTurn.start.IsZero() {
		current = c.pageTurn.page
	}
	next := current + direction
	if next < 0 || next >= len(c.Doc.Pages) {
		return
	}
	a, b := c.Doc.Pages[current], c.Doc.Pages[next]
	if !tabletScroll || a.Background.Type != "pdf" || b.Background.Type != "pdf" ||
		a.Background.PDFPath == "" || a.Background.PDFPath != b.Background.PDFPath {
		c.ScrollToPage(next)
		return
	}
	c.ScrollToPage(next)
	c.zooming = false // commit the current scale, never restart or refit it
	if reducedMotion {
		c.pan.Y, c.scrolling = c.panTarget, false
		c.current = next // consecutive commands in the same frame work too
		return
	}
	if now.IsZero() || c.scale <= 0 || c.panTarget == c.pan.Y {
		return
	}
	// Finite wall-clock motion, without a long asymptotic scrolling tail.
	c.pageTurn = pdfPageTurn{start: now, from: c.pan.Y, page: next, forward: direction > 0}
}

func (c *Canvas) advancePDFPageTurn(gtx layout.Context) bool {
	turn := &c.pageTurn
	if turn.start.IsZero() {
		return false
	}
	if !c.scrolling {
		c.pageTurn = pdfPageTurn{}
		return false
	}
	c.panTarget = c.clampPanY(c.panTarget, marginDp*gtx.Metric.PxPerDp, float32(c.view.Y))
	t := max(0, min(1, float32(c.now.Sub(turn.start))/float32(pdfPageTurnDuration)))
	if t >= 1 {
		c.pan.Y, c.scrolling = c.panTarget, false
		c.pageTurn = pdfPageTurn{}
		return true
	}
	turn.phase = t
	// Smoothstep keeps both ends calm, independent of refresh rate.
	c.pan.Y = turn.from + (c.panTarget-turn.from)*t*t*(3-2*t)
	gtx.Execute(op.InvalidateCmd{})
	return true
}

// A small soft shadow travels with the leading sheet edge, not with the
// screen. Input and annotations stay aligned to the exact same coordinates.
func (c *Canvas) drawPDFPageTurnEdge(gtx layout.Context, i int, x0, y0, x1, y1 float32) {
	turn := c.pageTurn
	if turn.start.IsZero() || !c.scrolling || i != turn.page {
		return
	}
	t := turn.phase
	alpha := uint8(36 * 4 * t * (1 - t))
	depth := min(float32(gtx.Dp(20)), (y1-y0)*0.08)
	if alpha == 0 || depth < 1 {
		return
	}
	from, to := y0, y0+depth
	if !turn.forward {
		from, to = y1, y1-depth
	}
	r := image.Rect(int(x0), int(min(from, to)), int(x1), int(max(from, to))).Intersect(image.Rectangle{Max: c.view})
	if r.Empty() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(x0, from), Stop2: f32.Pt(x0, to),
		Color1: color.NRGBA{A: alpha}, Color2: color.NRGBA{}}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}
