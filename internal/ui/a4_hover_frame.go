package ui

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// A4 is the maximum paper footprint, not a forced aspect ratio. Use
// the actual portrait, landscape or square page dimensions inside it.
func fittedHoverPaper(space image.Point, native f32.Point) image.Point {
	if space.X < 1 || space.Y < 1 {
		return image.Point{}
	}
	w, h := float64(space.X), float64(space.Y)
	w = min(w, h*210/297)
	h = w * 297 / 210
	x, y := float64(native.X), float64(native.Y)
	if x <= 0 || y <= 0 || math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		x, y = 210, 297
	}
	s := min(w/x, h/y)
	return image.Pt(max(1, int(math.Round(s*x))), max(1, int(math.Round(s*y))))
}

func hoverPaperFrame(gtx C, r image.Rectangle) {
	round := clip.UniformRRect(r, gtx.Dp(9))
	paint.FillShape(gtx.Ops, rgb(0xf9f7f2), round.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, rgb(0xcac4b9), clip.Stroke{Path: round.Path(gtx.Ops), Width: 1}.Op())
}

func hoverPaper(gtx C, r image.Rectangle) clip.Stack {
	cl := clip.Rect(r).Push(gtx.Ops)
	paint.Fill(gtx.Ops, rgb(0xffffff))
	return cl
}

// The requested raster is already fitted to the page and sharp at this
// viewport size. No interstitial dark background shows through PDF alpha.
func paintHoverRaster(gtx C, r image.Rectangle, im paint.ImageOp, size image.Point) {
	if size.X <= 0 || size.Y <= 0 || r.Empty() {
		return
	}
	scale := min(float32(r.Dx())/float32(size.X), float32(r.Dy())/float32(size.Y))
	at := f32.Pt(float32(r.Min.X)+(float32(r.Dx())-float32(size.X)*scale)/2, float32(r.Min.Y)+(float32(r.Dy())-float32(size.Y)*scale)/2)
	t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(at)).Push(gtx.Ops)
	defer t.Pop()
	im.Filter = paint.FilterLinear
	im.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func hoverSizedCard(gtx C, available image.Rectangle, native f32.Point, pad, header, footer int) (frame, paper image.Rectangle) {
	size := fittedHoverPaper(available.Size().Sub(image.Pt(2*pad, 2*pad+header+footer)), native)
	if size.X < gtx.Dp(60) || size.Y < gtx.Dp(35) {
		return image.Rectangle{}, image.Rectangle{}
	}
	paper = image.Rectangle{Min: image.Pt(pad, pad+header), Max: image.Pt(pad+size.X, pad+header+size.Y)}
	frame = image.Rectangle{Max: image.Pt(size.X+2*pad, size.Y+2*pad+header+footer)}
	return frame, paper
}
