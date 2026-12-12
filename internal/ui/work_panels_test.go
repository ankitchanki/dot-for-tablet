//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/unit"
)

func TestPairedTabletPanelsAlign(t *testing.T) {
	a := &App{showMenu: true, showSetup: true}
	g := C{
		Constraints: layout.Exact(image.Pt(1280, 800)),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	dir, in, fits := a.workPanelPlacement(g, 64, 10, 24, 70)
	if !fits || dir != layout.NE || a.pairedMenu != image.Rect(24, 64, 324, 730) ||
		in.Right != 24 || in.Top != 64 || in.Bottom != 70 {
		t.Fatalf("unbalanced panels: %v %v %v %t", dir, in, a.pairedMenu, fits)
	}
	g.Constraints = layout.Exact(image.Pt(600, 900))
	if _, _, fits := a.workPanelPlacement(g, 64, 10, 10, 70); fits || !a.pairedMenu.Empty() {
		t.Fatal("narrow layout must not overlap both panels")
	}
	a.showMenu = false
	if _, _, fits := a.workPanelPlacement(g, 64, 10, 10, 70); !fits {
		t.Fatal("Page setup should remain accessible by itself")
	}
}
