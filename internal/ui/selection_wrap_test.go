//go:build tabletpreview

package ui

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/widget"
)

func TestTabletSelectionControlsRemainTouchableAcrossWidths(t *testing.T) {
	for _, width := range []int{1280, 635, 440, 280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var buttons [17]widget.Clickable
			var rendered [17]int
			var selected [17]int
			var controls []layout.Widget
			for i := range buttons {
				i := i
				if i == 9 || i == 16 {
					controls = append(controls, nil)
				}
				controls = append(controls, func(gtx C) D {
					rendered[i]++
					return buttons[i].Layout(gtx, func(gtx C) D {
						semantic.Button.Add(gtx.Ops)
						semantic.DescriptionOp(fmt.Sprint(i)).Add(gtx.Ops)
						switch {
						case i == 16:
							return D{Size: image.Pt(190, 42)} // opacity
						case i >= 9:
							return D{Size: image.Pt(34, 38)} // colour swatches
						default:
							return D{Size: image.Pt(36, 36)}
						}
					})
				})
			}
			var r input.Router
			var size image.Point
			_, tap := penDockTestFramesWithRouter(&r, image.Pt(width, 520), func(gtx C) {
				for i := range buttons {
					if buttons[i].Clicked(gtx) {
						selected[i]++
					}
				}
				size = wrapSelectionControls(gtx, controls).Size
			})
			if size.X > width || (size.Y == 42) != (width == 1280) {
				t.Fatalf("wrong wrap dimensions at width %d: %v", width, size)
			}
			if width == 1280 && size != image.Pt(770, 42) {
				t.Fatalf("full-width row size changed: %v", size)
			}
			for i := range buttons {
				if rendered[i] != 1 {
					t.Fatalf("control %d rendered %d times in the first frame", i, rendered[i])
				}
			}
			viewport := image.Rectangle{Max: size}
			var b [17]image.Rectangle
			for _, n := range r.AppendSemantics(nil) {
				var i int
				if _, err := fmt.Sscanf(n.Desc.Description, "%d", &i); err == nil && i >= 0 && i < len(b) {
					b[i] = n.Desc.Bounds
				}
			}
			for i, box := range b {
				if box.Empty() || !box.In(viewport) {
					t.Fatalf("control %d clipped at width %d: %v (viewport %v)", i, width, box, viewport)
				}
				if i < 9 && box.Dx() != 36 {
					t.Fatalf("lost touch target width: %v", box)
				}
				tap(box.Min.X+box.Dx()/2, box.Min.Y+box.Dy()/2)
				if selected[i] != 1 {
					t.Fatalf("touch to control %d registered %d times", i, selected[i])
				}
			}
		})
	}
}
