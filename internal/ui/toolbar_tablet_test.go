//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/settings"
)

func TestTabletToolbarSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newKeyApp(t, document.New()).App
	b := &a.barUI
	frame, tap := penDockTestFrames(image.Pt(430, 90), func(gtx C) {
		gtx.Constraints.Min = image.Point{}
		a.toolbarSettingsClicks(gtx)
		a.toolbarRows()[0].control(gtx)
	})
	b.edge[1].Click()
	b.align[0].Click()
	b.height[0].Click()
	b.side[0].Click()
	frame()
	tap(19, 15)
	want := settings.TabletLayout{Edge: "bottom", Align: "left", ZoomLeft: true, ZoomTop: true, Locked: true}
	if got := settings.Load().TabletLayout; got != want {
		t.Fatalf("persistence: %+v", got)
	}
	b.edge[2].Click()
	b.reset.Click()
	frame()
	if a.cfg.TabletLayout != want {
		t.Error("moved while locked")
	}
	tap(19, 15)
	frame()
	want.Locked = false
	if a.cfg.TabletLayout != want {
		t.Error("replayed while unlocking")
	}
	b.reset.Click()
	frame()
	if settings.Load().TabletLayout != (settings.TabletLayout{}) {
		t.Error("reset failed")
	}
}

func TestTabletToolbarGeometry(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	a.cfg.KeepButtons, a.cfg.PenDock = true, true
	a.penDock.fullTools = true // the explicitly revealed toolbar must keep its configured geometry
	for _, sz := range []image.Point{{1280, 800}, {800, 1280}, {480, 620}, {350, 300}} {
		frame, _ := penDockTestFrames(sz, func(gtx C) { drainBlocker(gtx); a.canvasArea(gtx) })
		for _, edge := range toolbarEdges {
			for _, align := range toolbarAlign {
				for zoom := range 4 {
					p := settings.TabletLayout{Edge: edge, Align: align, ZoomTop: zoom < 2, ZoomLeft: zoom%2 == 0, AlwaysZoom: true, Locked: true}
					a.cfg.TabletLayout = p
					frame()
					r := a.lastDock
					rects := []image.Rectangle{r, a.tourUI.menu, a.tourUI.actions, a.tourUI.zoom}
					for i, rc := range rects {
						if rc.Empty() || !rc.In(image.Rectangle{Max: sz}) {
							t.Fatalf("%v %+v out of bounds: %v", sz, p, rects)
						}
						for _, other := range rects[:i] {
							if rc.Overlaps(other) {
								t.Fatalf("%v %+v overlap: %v", sz, p, rects)
							}
						}
					}
					if (edge == "left" || edge == "right") && (r.Dx() > r.Dy() || (r.Min.X == 10) != (edge == "left")) {
						t.Fatalf("wrong side: %v %v %v", sz, p, rects)
					}
					if (edge == "" || edge == "bottom") && sz.X >= 800 {
						if align == "left" && r.Min.X != 10 || align == "right" && r.Max.X != sz.X-10 || align == "" && absToolbarTest(r.Min.X+r.Max.X-sz.X) > 1 {
							t.Fatalf("alignment: %v %v %v", sz, p, rects)
						}
					}
					z := a.tourUI.zoom
					if (z.Min.X == 10) != p.ZoomLeft || (z.Min.Y == 10) != p.ZoomTop {
						t.Fatalf("zoom: %v %v %v", sz, p, rects)
					}
				}
			}
		}
	}
}
func absToolbarTest(x int) int { return max(x, -x) }

func TestTabletToolbarTouch(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	a.cv.SetTool(canvas.Hand)
	a.cfg.TabletLayout = settings.TabletLayout{Edge: "right", AlwaysZoom: true, Locked: true}
	frame, tap := penDockTestFrames(image.Pt(1000, 800), func(gtx C) { drainBlocker(gtx); a.handleClicks(gtx); a.canvasArea(gtx) })
	r := a.lastDock
	tap((r.Min.X+r.Max.X)/2, r.Min.Y+104)
	if a.cv.Tool != canvas.Pen || a.doc.Dirty {
		t.Fatal("pen tap failed or reached canvas")
	}
	a.focus = true
	frame()
	if !a.tourUI.zoom.Empty() || !a.tourUI.menu.Empty() {
		t.Fatal("focus mode should hide corners")
	}
	a.focus = false
	a.cfg.TabletLayout = settings.TabletLayout{}
	frame()
	if a.barUI.custom || a.lastDock.Min.Y != 10 {
		t.Fatal("did not restore default toolbar")
	}
}
