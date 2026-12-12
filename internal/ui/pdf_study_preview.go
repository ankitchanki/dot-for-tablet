package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"dot/internal/document"
	"dot/internal/pdf"
	"gioui.org/f32"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// A compact fallback for devices where an offscreen GPU surface cannot be
// allocated. Show the page and actual ink, not empty placeholder artwork.
// It never mutates the original page or runs unless the user requests Peek.
func studyInkPreview(p *document.Page) image.Image {
	const maxW, maxH = 304, 360
	if p == nil || !(p.Width > 0 && p.Height > 0) || p.Width > 1e7 || p.Height > 1e7 {
		return nil
	}
	s := min(maxW/p.Width, maxH/p.Height)
	w, h := max(1, int(p.Width*s+.5)), max(1, int(p.Height*s+.5))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	paper := p.Background.Color
	if paper.A == 0 {
		paper = document.White
	}
	draw.Draw(img, img.Bounds(), image.NewUniform(paper), image.Point{}, draw.Src)
	hasContent := false
	if p.Background.Type == "pdf" && p.Background.PDFPath != "" {
		src, err := pdf.PreviewVisible(p.Background.PDFPath, p.Background.PDFPage)
		if err == nil && src != nil {
			xdraw.ApproxBiLinear.Scale(img, img.Bounds(), src, src.Bounds(), draw.Over, nil)
			hasContent = true
		}
	}
	// A finite segment budget keeps unusually ink-heavy pages from delaying
	// interaction. This is a thumbnail; Open always shows the full notebook.
	const segmentBudget = 6000
	budget := segmentBudget
	for _, l := range p.Layers {
		if l.Hidden || budget <= 0 {
			continue
		}
		for _, item := range l.Items {
			st, ok := item.(*document.Stroke)
			if !ok || len(st.Points) == 0 || st.Color.A == 0 {
				continue
			}
			if budget <= 0 {
				break
			}
			budget -= paintStudyInk(img, st, s, budget)
			hasContent = true
		}
	}
	if !hasContent {
		return nil // ordinary preview still falls back to the text sample
	}
	return img
}

func paintStudyInk(dst *image.RGBA, st *document.Stroke, s float32, budget int) int {
	addLine := func(r *vector.Rasterizer, a, b, n f32.Point) {
		r.MoveTo(a.X+n.X, a.Y+n.Y)
		r.LineTo(b.X+n.X, b.Y+n.Y)
		r.LineTo(b.X-n.X, b.Y-n.Y)
		r.LineTo(a.X-n.X, a.Y-n.Y)
		r.ClosePath()
	}
	valid := func(p f32.Point) bool {
		return math.Abs(float64(p.X)) < 1e7 && math.Abs(float64(p.Y)) < 1e7
	}
	half := max(.55, min(24, .5*st.Width*s))
	if math.IsNaN(float64(half)) {
		half = .65
	}
	n := min(len(st.Points), max(1, budget))
	box := image.Rectangle{}
	set := false
	for _, p := range st.Points[:n] {
		if !valid(p) {
			continue
		}
		x, y := int(p.X*s), int(p.Y*s)
		r := image.Rect(x, y, x+1, y+1).Inset(-int(half + 2))
		if set {
			box = box.Union(r)
		} else {
			box, set = r, true
		}
	}
	box = box.Intersect(dst.Bounds())
	if box.Empty() {
		return n
	}
	r := vector.NewRasterizer(box.Dx(), box.Dy())
	offset := f32.Pt(float32(box.Min.X), float32(box.Min.Y))
	pt := func(p f32.Point) f32.Point { return p.Mul(s).Sub(offset) }
	for i, cur := range st.Points[:n] {
		if !valid(cur) {
			continue
		}
		b := pt(cur)
		if i == 0 || !valid(st.Points[i-1]) {
			addLine(r, b.Sub(f32.Pt(half, 0)), b.Add(f32.Pt(half, 0)), f32.Pt(0, half))
			continue
		}
		a := pt(st.Points[i-1])
		d := b.Sub(a)
		m := float32(math.Hypot(float64(d.X), float64(d.Y)))
		if m > 0 {
			addLine(r, a, b, f32.Pt(-d.Y, d.X).Mul(half/m))
		}
	}
	c := st.Color
	if c == (color.NRGBA{}) {
		return n
	}
	r.Draw(dst, box, image.NewUniform(c), image.Point{})
	return n
}
