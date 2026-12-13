package export

import (
	"context"
	"image/color"
	"testing"

	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
)

func TestSharpPreviewActuallyRendersNotebookStrokes(t *testing.T) {
	probe, err := headless.NewWindow(16, 16)
	if err != nil {
		t.Skipf("no offscreen renderer: %v", err)
	}
	probe.Release()
	page := document.NewPage(600, 800, document.StylePlain, document.White)
	page.Layers[0].Items = append(page.Layers[0].Items, &document.Stroke{
		Tool: document.ToolPen, Color: color.NRGBA{R: 20, G: 20, B: 20, A: 255}, Width: 3,
		Points: []f32.Point{{X: 45, Y: 95}, {X: 310, Y: 175}},
	})
	out, err := SharpPreview(context.Background(), page, 820, 1100)
	if err != nil {
		t.Fatal(err)
	}
	b := out.Bounds()
	if b.Dx() != 820 || b.Dy() < 1090 {
		t.Fatalf("unexpected full notebook render: %v", b)
	}
	dark := 0
	for y := 100; y < 300; y++ {
		for x := 40; x < 450; x++ {
			r, g, b, a := out.At(x, y).RGBA()
			if r < 0x8000 && g < 0x8000 && b < 0x8000 && a > 0xc000 {
				dark++
			}
		}
	}
	if dark < 500 {
		t.Fatalf("preview did not rasterize enough ink: %d dark pixels", dark)
	}
}
