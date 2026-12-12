package canvas

import (
	"bytes"
	"image"
	"math/rand/v2"
	"testing"
)

func oldInkOnClear(img *image.RGBA) {
	lin, enc := srgbTables()
	px := img.Pix
	for i := 0; i+3 < len(px); i += 4 {
		r, g, b := lin[px[i]], lin[px[i+1]], lin[px[i+2]]
		m := min(r, g, b)
		a := ((linOne-m)*255 + linOne - 1) / linOne
		w := linOne - a*linOne/255
		px[i], px[i+1], px[i+2], px[i+3] = enc[sub0(r, w)], enc[sub0(g, w)], enc[sub0(b, w)], uint8(a)
	}
}

func TestTabletPDFColorConversionMatchesOriginalForEveryRGB(t *testing.T) {
	got := image.NewRGBA(image.Rect(0, 0, 256, 256))
	want := image.NewRGBA(got.Bounds())
	for r := range 256 {
		p := 0
		for g := range 256 {
			for b := range 256 {
				got.Pix[p], got.Pix[p+1], got.Pix[p+2], got.Pix[p+3] = byte(r), byte(g), byte(b), 255
				p += 4
			}
		}
		copy(want.Pix, got.Pix)
		oldInkOnClear(want)
		inkOnClear(got)
		if !bytes.Equal(want.Pix, got.Pix) {
			t.Fatalf("PDF printable color changed for red channel %d", r)
		}
	}
}

func BenchmarkTabletPDFColorConversion(b *testing.B) {
	base := image.NewRGBA(image.Rect(0, 0, 1684, 2382))
	buf := image.NewRGBA(base.Bounds())
	rng := rand.New(rand.NewPCG(5, 6))
	for _, s := range []string{"text_mix", "full_color"} {
		b.Run(s, func(b *testing.B) {
			for i := 0; i < len(base.Pix); i += 4 {
				r, g, blue := byte(rng.Uint32()), byte(rng.Uint32()), byte(rng.Uint32())
				if s == "text_mix" && i%40 != 0 {
					if i%28 != 0 {
						r = 255
					}
					g, blue = r, r
				}
				base.Pix[i], base.Pix[i+1], base.Pix[i+2], base.Pix[i+3] = r, g, blue, 255
			}
			for _, f := range []struct {
				name string
				run  func(*image.RGBA)
			}{{"original", oldInkOnClear}, {"lookups", inkOnClear}} {
				b.Run(f.name, func(b *testing.B) {
					for range b.N {
						copy(buf.Pix, base.Pix)
						f.run(buf)
					}
				})
			}
		})
	}
}
