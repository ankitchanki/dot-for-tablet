package document

import (
	"image/color"
	"math"

	"gioui.org/f32"
)

// StickyName is a Dot notebook extension, separate from printable text and
// from ink. Content is only shown after opening the marker.
const StickyName = "inksticky"

const StickySize = 20

var stickyPalette = [...]color.NRGBA{
	{0xff, 0xdc, 0x75, 0xff}, {0xff, 0xa9, 0xc8, 0xff}, {0xa8, 0xe0, 0x8f, 0xff},
	{0x94, 0xd8, 0xf6, 0xff}, {0xcf, 0xb9, 0xff, 0xff},
}

var StickyColorNames = [...]string{"Yellow", "Pink", "Green", "Blue", "Lavender"}

func StickyColor(i int) color.NRGBA {
	return stickyPalette[max(0, min(i, len(stickyPalette)-1))]
}

func StickyColorIndex(e *RawElement) int {
	i := e.Float("palette")
	if i < 0 || i >= float32(len(stickyPalette)) || math.IsNaN(float64(i)) {
		return 0
	}
	return int(i)
}

func StickyPosition(e *RawElement, p *Page) f32.Point {
	return ClampSticky(f32.Pt(e.Float("x"), e.Float("y")), p)
}

func ClampSticky(pos f32.Point, p *Page) f32.Point {
	valid := func(v, extent float32) float32 {
		if math.IsNaN(float64(v)) {
			v = 0
		}
		return max(0, min(v, max(0, extent-StickySize)))
	}
	return f32.Pt(valid(pos.X, p.Width), valid(pos.Y, p.Height))
}

func NewSticky(pos f32.Point, palette int, body string) *RawElement {
	e := &RawElement{Name: StickyName}
	e.SetAttr("x", num(pos.X))
	e.SetAttr("y", num(pos.Y))
	e.SetAttr("palette", num(float32(max(0, min(palette, len(stickyPalette)-1)))))
	e.SetText(body)
	return e
}

// StickyWord is the exact PDF text label and page-local bounds. The draggable
// marker has its own coordinates and stays independent of the word.
func StickyWord(e *RawElement) (string, Rect) {
	word := e.Attr("word")
	box := Rect{Min: f32.Pt(e.Float("wordLeft"), e.Float("wordTop")), Max: f32.Pt(e.Float("wordRight"), e.Float("wordBottom"))}
	if word == "" || !finiteSticky(box.Min.X, box.Min.Y, box.Max.X, box.Max.Y) || box.Min.X >= box.Max.X || box.Min.Y >= box.Max.Y {
		return "", Rect{}
	}
	return word, box
}

func finiteSticky(values ...float32) bool {
	for _, n := range values {
		if math.IsNaN(float64(n)) || math.IsInf(float64(n), 0) {
			return false
		}
	}
	return true
}

func SetStickyWord(e *RawElement, word string, box Rect) {
	e.SetAttr("word", word)
	e.SetAttr("wordLeft", num(box.Min.X))
	e.SetAttr("wordTop", num(box.Min.Y))
	e.SetAttr("wordRight", num(box.Max.X))
	e.SetAttr("wordBottom", num(box.Max.Y))
}
