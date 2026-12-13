//go:build tabletpreview

package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

func TestPDFHoverFallbackFillsThePaperWhileLoading(t *testing.T) {
	a := newSharedApp(t)
	window := image.Pt(430, 520)
	w, err := headless.NewWindow(window.X, window.Y)
	if err != nil {
		t.Skipf("no offscreen renderer: %v", err)
	}
	defer w.Release()
	thumb := image.NewRGBA(image.Rect(0, 0, 42, 59))
	for y := 0; y < 59; y++ {
		for x := 0; x < 42; x++ {
			c := color.RGBA{255, 255, 255, 255}
			if x < 4 || x >= 38 {
				c = color.RGBA{20, 35, 160, 255}
			}
			thumb.SetRGBA(x, y, c)
		}
	}
	area := image.Rect(50, 35, 395, 484)
	note := &noteInfo{path: "sample.PDF", name: "PDF sample", thumb: paint.NewImageOp(thumb), thumbSize: thumb.Bounds().Size()}
	for _, loading := range []bool{false, true} {
		var ops op.Ops
		g := C{Ops: &ops, Constraints: layout.Exact(window), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		a.homeUI.penPreview.at = image.Pt(10, 40)
		a.homeUI.penPreview.sharpLoading = loading
		a.drawHomePenPreview(g, note, area)
		frame, paper := hoverSizedCard(g, area, f32.Pt(42, 59), 5, 0, 35)
		paper = paper.Add(image.Pt(area.Min.X, area.Min.Y+(area.Dy()-frame.Dy())/2))
		if err = w.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		out := image.NewRGBA(image.Rectangle{Max: window})
		if err = w.Screenshot(out); err != nil {
			t.Fatal(err)
		}
		for _, x := range []int{paper.Min.X + 5, paper.Max.X - 6} {
			c := out.RGBAAt(x, paper.Min.Y+paper.Dy()/2)
			if c.B < 130 || c.R > 60 {
				t.Fatalf("loading=%v, full page did not reach paper edge at %d: %v", loading, x, c)
			}
		}
	}
}
