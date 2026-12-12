package canvas

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"

	"dot/internal/marks"
)

// Measurement belongs to a canvas, not to the app window: a split pane,
// rotation or a density change can all alter the available rectangle.
type pdfReader struct {
	restore              marks.PDFView
	size                 image.Point
	density, fit, top    float32
	padding, lastPadding pdfInsets
	manual               bool
}

func (c *Canvas) initPDFReader() {
	if !tabletScroll {
		return
	}
	if c.reader != nil {
		c.Zoom = 1.25 // the following non-PDF notebook mustn't inherit PDF fit
		c.reader = nil
	}
	if c.Doc != nil {
		for _, p := range c.Doc.Pages {
			if p.Background.Type == "pdf" {
				c.reader = &pdfReader{}
				break
			}
		}
	}
}

// RestorePDFView is applied before the first visible pages are requested.
// The old document's viewport may have a different size, or none at all.
func (c *Canvas) RestorePDFView(v marks.PDFView) {
	if r := c.reader; r != nil && r.size.X == 0 {
		r.restore = v
	}
}

type pdfInsets struct{ side, top, bottom int }

// PDFPadding reserves space for floating tablet controls, in pixels.
func (c *Canvas) PDFPadding(side, top, bottom int) {
	if r := c.reader; r != nil {
		r.padding = pdfInsets{side, top, bottom}
	}
}

// PDFView uses the top reading line and horizontal centre rather than a
// screen pixel origin. Changing orientation thus keeps the same passage.
func (c *Canvas) PDFView() (v marks.PDFView, ready, moving bool) {
	r := c.reader
	if r == nil || r.size.X == 0 || c.scale <= 0 {
		return
	}
	if p := c.Current() + 1; p > 1 {
		v.Page = p
	}
	v.X = c.pan.X / c.scale
	v.Y = (c.pan.Y + r.top - 2*marginDp*r.density) / c.scale
	if r.manual || c.Zoom != r.fit {
		v.Zoom = c.Zoom
	}
	return v, true, c.pdfMoving()
}

func (c *Canvas) minimumZoom() float32 {
	// Architectural sheets and very narrow panes may need less than 10%.
	// Pinching that view must not jump up to 10% on the very first frame.
	if r := c.reader; r != nil && r.fit > 0 {
		return min(minZoom, r.fit, c.Zoom)
	}
	return minZoom
}

func (c *Canvas) placePDF(gtx layout.Context) {
	r := c.reader
	if r == nil || len(c.Doc.Pages) == 0 || c.view.X <= 0 || c.view.Y <= 0 {
		return
	}
	dp := gtx.Metric.PxPerDp
	if dp <= 0 || (r.size == c.view && dp == r.density && r.padding == r.lastPadding) {
		return
	}
	p := c.Doc.Pages[0]
	if !(p.Width > 0 && p.Height > 0) {
		return
	}
	v := r.restore
	if r.size.X != 0 {
		v, _, _ = c.PDFView()
		c.zooming, c.scrolling = false, false
	}
	r.size, r.density, r.lastPadding = c.view, dp, r.padding
	w, h := float32(c.view.X), float32(c.view.Y)
	side := min(w*.45, max(marginDp*dp, float32(r.padding.side)))
	r.top = min(h*.45, max(2*marginDp*dp, float32(r.padding.top)))
	bottom := min(h*.45, max(2*marginDp*dp, float32(r.padding.bottom)))
	r.fit = min(maxZoom, (w-2*side)/(p.Width*dp), (h-r.top-bottom)/(p.Height*dp))
	if !(r.fit > 0) {
		r.fit = minZoom
	}
	c.Zoom = r.fit
	r.manual = v.Zoom > 0 && v.Zoom <= maxZoom
	if r.manual {
		c.Zoom = v.Zoom
	}
	s := c.Zoom * dp
	c.pan = f32.Pt(v.X*s, v.Y*s)
	if math.IsNaN(float64(c.pan.X+c.pan.Y)) || math.IsInf(float64(c.pan.X+c.pan.Y), 0) {
		c.pan = f32.Point{}
	}
	c.pan.Y += 2*marginDp*dp - r.top
}
