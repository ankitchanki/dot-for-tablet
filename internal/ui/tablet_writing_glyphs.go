package ui

import (
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type writingGlyphPath struct {
	path clip.Path
	g    C
	size float32
}

func startWritingGlyph(g C, sz int) writingGlyphPath {
	p := writingGlyphPath{g: g, size: float32(sz) / 24}
	p.path.Begin(g.Ops)
	return p
}

func (p *writingGlyphPath) at(x, y float32) f32.Point { return f32.Pt(x*p.size, y*p.size) }
func (p *writingGlyphPath) move(x, y float32)         { p.path.MoveTo(p.at(x, y)) }
func (p *writingGlyphPath) line(x, y float32)         { p.path.LineTo(p.at(x, y)) }
func (p *writingGlyphPath) quad(x, y, toX, toY float32) {
	p.path.QuadTo(p.at(x, y), p.at(toX, toY))
}

// A single folded sheet, rather than two bands that look like a list or split view.
var gPageOutline glyph = func(g C, sz int, fg color.NRGBA) {
	p := startWritingGlyph(g, sz)
	p.move(6.4, 2.8)
	p.line(14.4, 2.8)
	p.line(19.1, 7.6)
	p.line(19.1, 19.8)
	p.quad(19.1, 21.2, 17.7, 21.2)
	p.line(6.4, 21.2)
	p.quad(5, 21.2, 5, 19.8)
	p.line(5, 4.2)
	p.quad(5, 2.8, 6.4, 2.8)
	p.path.Close()
	p.move(14.4, 3)
	p.line(14.4, 7.8)
	p.line(19, 7.8)
	p.move(8.4, 11.6)
	p.line(15.7, 11.6)
	p.move(8.4, 15.4)
	p.line(13.4, 15.4)
	paint.FillShape(g.Ops, fg, clip.Stroke{Path: p.path.End(), Width: 1.8 * p.size}.Op())
}

// Each icon has a different silhouette, at matching optical size across
// the normal tablet toolbar and PenDock. Color comes only from the UI tint.
var gTabletPen glyph = func(g C, sz int, fg color.NRGBA) {
	p := startWritingGlyph(g, sz)
	p.move(10.3, 8.2)
	p.line(11.2, 4.4)
	p.line(12, 2.4)
	p.line(12.8, 4.4)
	p.line(13.7, 8.2)
	p.path.Close()
	p.move(9.7, 10)
	p.line(14.3, 10)
	p.line(15.2, 19.6)
	p.quad(15.4, 21.9, 13.2, 21.9)
	p.line(10.8, 21.9)
	p.quad(8.6, 21.9, 8.8, 19.6)
	p.path.Close()
	paint.FillShape(g.Ops, fg, clip.Outline{Path: p.path.End()}.Op())
}

var gTabletHighlight glyph = func(g C, sz int, fg color.NRGBA) {
	p := startWritingGlyph(g, sz)
	p.move(7.4, 8.3)
	p.line(7.4, 5.4)
	p.line(16.6, 2.7)
	p.line(16.6, 8.3)
	p.path.Close()
	p.move(5.7, 12.4)
	p.quad(5.7, 10.2, 7.9, 10.2)
	p.line(16.1, 10.2)
	p.quad(18.3, 10.2, 18.3, 12.4)
	p.line(18.3, 19.6)
	p.quad(18.3, 21.8, 16.1, 21.8)
	p.line(7.9, 21.8)
	p.quad(5.7, 21.8, 5.7, 19.6)
	p.path.Close()
	paint.FillShape(g.Ops, fg, clip.Outline{Path: p.path.End()}.Op())
}

var gTabletEraser glyph = func(g C, sz int, fg color.NRGBA) {
	p := startWritingGlyph(g, sz)
	p.move(3.8, 13.3)
	p.line(12.6, 4.1)
	p.quad(14.2, 2.5, 16, 4.1)
	p.line(20, 7.9)
	p.quad(21.7, 9.5, 20.1, 11.3)
	p.line(11.6, 20)
	p.line(8.7, 20)
	p.line(3.9, 16.4)
	p.quad(2.1, 14.9, 3.8, 13.3)
	p.path.Close()
	p.move(8.2, 9.6)
	p.line(15.6, 16)
	p.move(11.3, 20)
	p.line(21, 20)
	paint.FillShape(g.Ops, fg, clip.Stroke{Path: p.path.End(), Width: 1.8 * p.size}.Op())
}

var gTabletLasso glyph = func(g C, sz int, fg color.NRGBA) {
	p := startWritingGlyph(g, sz)
	const dots = 10
	for i := range dots {
		a := 2 * math.Pi * float64(i) / dots
		x, y := 12.2+float32(math.Cos(a))*8.2, 10+float32(math.Sin(a))*6.4
		p.move(x, y)
		b := a + .36
		p.line(12.2+float32(math.Cos(b))*8.2, 10+float32(math.Sin(b))*6.4)
	}
	p.move(6.5, 15.1)
	p.quad(3.7, 18.3, 7.2, 20.5)
	p.quad(9.3, 21.9, 11.2, 20.2)
	paint.FillShape(g.Ops, fg, clip.Stroke{Path: p.path.End(), Width: 1.65 * p.size}.Op())
}
