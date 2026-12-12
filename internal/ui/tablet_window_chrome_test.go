//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"gioui.org/app"
	"gioui.org/gpu/headless"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"dot/internal/canvas"
)

func TestTabletEdgePaintCannotCoverSafeContent(t *testing.T) {
	for _, sample := range []app.Insets{
		{},
		{Top: 27, Bottom: 21},
		{Top: 27, Left: 17, Right: 9, Bottom: 48},
		{Bottom: 441},
	} {
		for _, ratio := range []float32{1, 1.35, 2.5} {
			e := app.FrameEvent{Insets: sample, Metric: unit.Metric{PxPerDp: ratio}, Size: image.Pt(1880, 1600)}
			x, y := e.Metric.Dp(sample.Left), e.Metric.Dp(sample.Top)
			safe := image.Pt(e.Size.X-x-e.Metric.Dp(sample.Right), e.Size.Y-y-e.Metric.Dp(sample.Bottom))
			safeBox := image.Rectangle{Max: safe}
			a, b, c, d := tabletInsetRects(e, safe)
			region := image.Rect(-x, -y, e.Size.X-x, e.Size.Y-y)
			count := safeBox.Dx() * safeBox.Dy()
			var old []image.Rectangle
			for _, r := range []image.Rectangle{a, b, c, d} {
				if r.Empty() {
					continue
				}
				if !r.In(region) || r.Overlaps(safeBox) {
					t.Fatalf("overlap at inset %+v: %v", sample, r)
				}
				for _, other := range old {
					if r.Overlaps(other) {
						t.Fatalf("duplicate paint at %+v", sample)
					}
				}
				old = append(old, r)
				count += r.Dx() * r.Dy()
			}
			if count != region.Dx()*region.Dy() {
				t.Fatalf("incomplete background at %+v", sample)
			}
		}
	}
}

func TestTabletEdgeColorsFollowActualSurfaceAndTheme(t *testing.T) {
	a := &App{}
	defer applyTheme(false, nil)
	for _, light := range []bool{false, true} {
		applyTheme(light, nil)
		a.home = true
		if p, q := a.windowChromeColors(); p != homeBG || q != homeBG {
			t.Fatal("Library band not matched")
		}
		a.home = false
		if p, q := a.windowChromeColors(); p != canvas.DeskColor || q != canvas.DeskColor {
			t.Fatal("Reader band not matched")
		}
		a.pane = &App{}
		if p, q := a.windowChromeColors(); p != cSurface || q != canvas.DeskColor {
			t.Fatal("Shared tabs band not matched")
		}
		a.pane = nil
	}
}

func TestTabletEdgePixelsMatchAdjacentAppSurface(t *testing.T) {
	var ops op.Ops
	e := app.FrameEvent{Insets: app.Insets{Top: 28, Left: 6, Right: 7, Bottom: 22}, Metric: unit.Metric{PxPerDp: 1}, Size: image.Pt(360, 480)}
	w, err := headless.NewWindow(e.Size.X, e.Size.Y)
	if err != nil {
		t.Skip(err)
	}
	defer w.Release()
	defer applyTheme(false, nil)
	for _, light := range []bool{false, true} {
		applyTheme(light, nil)
		for _, library := range []bool{false, true} {
			a := &App{home: library}
			top, bottom := a.windowChromeColors()
			g := app.NewContext(&ops, e)
			paint.FillShape(g.Ops, top, clip.Rect{Max: g.Constraints.Max}.Op())
			// Pre-populate the cached contrast to exercise paint only; GUI
			// option delivery is checked separately in the Android APK.
			edge := tabletWindowChrome{top: top, bottom: bottom}
			edge.draw(nil, a, e, g)
			if err := w.Frame(&ops); err != nil {
				t.Fatal(err)
			}
			img := image.NewRGBA(image.Rectangle{Max: e.Size})
			if err := w.Screenshot(img); err != nil {
				t.Fatal(err)
			}
			for _, pair := range [][4]int{{200, 14, 200, 30}, {200, 472, 200, 455}} {
				x, y, u, v := pair[0], pair[1], pair[2], pair[3]
				if img.RGBAAt(x, y) != img.RGBAAt(u, v) || img.RGBAAt(x, y).A != 255 {
					t.Fatalf("edge seam at %v: %v vs %v", pair, img.RGBAAt(x, y), img.RGBAAt(u, v))
				}
			}
		}
	}
}
