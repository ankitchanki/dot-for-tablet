//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

func TestTabletPredictiveBack(t *testing.T) {
	old := motionOff
	defer func() { motionOff = old }()
	for _, off := range []bool{false, true} {
		motionOff = off
		for _, route := range []backRoute{backHome, backNotebook, backSettings} {
			a := newKeyApp(t, document.New()).App
			a.home = route == backHome
			a.settingsUI.on, a.settingsUI.over = a.home, !a.home
			a.penDock.guide = route == backSettings
			a.doc.Dirty = true
			var g backGesture
			g.reset()
			initial := g.token
			for _, p := range []float32{0, .5, 0, -.7, 0} {
				if !g.change(initial, p, false) {
					t.Fatal("progress dropped")
				}
				g.apply(a, route)
				want := p
				if off {
					want = 0
				}
				if a.backDestination() != route || a.backShift+a.guideShift != want || !a.doc.Dirty {
					t.Fatalf("route %d, motion off %v: bad partial/cancel at %v", route, off, p)
				}
			}
			if !g.change(initial, 0, true) || g.change(initial, 0, true) {
				t.Fatal("commit not latched exactly once")
			}
			g.apply(a, route)
			g.apply(a, route)
			if route == backSettings {
				if a.penDock.guide || !a.settingsUI.over {
					t.Fatal("guide also closed Settings")
				}
			} else if a.backDestination() != backSystem || a.home != (route == backHome) {
				t.Fatal("wrong destination after commit")
			}
			g.reset()
			if g.change(initial, 0, true) {
				t.Fatal("accepted stale callback")
			}
		}
	}
}

func TestTabletBackPreviewLayouts(t *testing.T) {
	old := motionOff
	motionOff = false
	defer func() { motionOff = old }()
	a := newKeyApp(t, document.New()).App
	a.home, a.settingsUI.on = true, true
	a.results = make(chan func(), 64)
	a.homeUI.search.SetText("geometry")
	var r input.Router
	for _, p := range []float32{0, .45, -.6, 0} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(), Constraints: layout.Exact(image.Pt(1100, 800)), Source: r.Source()}
		backGesture{progress: p}.apply(a, backHome)
		a.homeView(gtx)
		r.Frame(&ops)
		if _, ok := a.homeUI.geo["search"]; ok != (p != 0) {
			t.Errorf("underlying notebook search visible = %v at progress %v", ok, p)
		}
		if a.homeUI.search.Text() != "geometry" || !a.settingsUI.on || a.doc.Dirty {
			t.Fatal("preview changed state")
		}
	}
	a.penDock.guide = true
	backGesture{commit: true}.apply(a, backHome)
	if !a.settingsUI.on || !a.penDock.guide {
		t.Fatal("old gesture dismissed new modal")
	}
}
