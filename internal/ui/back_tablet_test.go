//go:build tabletpreview

package ui

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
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

func TestNamedReaderPredictiveBackPreviewsLibraryAndSavesInOrder(t *testing.T) {
	old := motionOff
	motionOff = false
	defer func() { motionOff = old }()
	d := document.New()
	d.Pages = append(d.Pages, document.New().Pages[0])
	k := newKeyApp(t, d)
	a := k.App
	a.cfg.SaveDir = t.TempDir()
	a.path = filepath.Join(a.cfg.SaveDir, "annotation.dott")
	a.results = make(chan func(), 16)
	if a.backDestination() != backSystem {
		t.Fatal("cold-reader Android Back must remain system owned")
	}
	a.homeUI.sig = 1
	card := &noteInfo{name: "annotation", path: a.path, pages: 2, loaded: true}
	a.homeUI.notes, a.homeUI.all = []*noteInfo{card}, []*noteInfo{card}
	a.homeUI.search.SetText("annotation")
	if a.backDestination() != backReaderLibrary {
		t.Fatalf("named reader should return to Library, got route %d", a.backDestination())
	}
	var ops op.Ops
	now := time.Now()
	run := func(p float32) {
		t.Helper()
		ops.Reset()
		g := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now, Constraints: layout.Exact(image.Pt(1220, 810)), Source: k.r.Source()}
		backGesture{progress: p}.apply(a, backReaderLibrary)
		if got := a.drawReaderBackPreview(g); got != (p != 0) {
			t.Fatalf("preview present=%v for %v", got, p)
		}
		k.r.Frame(&ops)
		if a.home || a.homeUI.saving || a.homeUI.search.Text() != "annotation" || a.homeUI.notes[0] != card {
			t.Fatal("progress mutated the live Library")
		}
	}
	d.Dirty = true
	run(.55)
	before, zoom := a.cv.Current(), a.cv.Zoom
	for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
		k.r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(443, 105)})
		run(-.62)
	}
	run(0)
	if a.readerBack.paintedRoute != backSystem || a.home || !d.Dirty || a.cv.Current() != before || a.cv.Zoom != zoom {
		t.Fatal("cancel changed the reader or kept preview resources")
	}
	backGesture{commit: true}.apply(a, backReaderLibrary)
	if a.home || !a.homeUI.saving {
		t.Fatal("Library exposed before the ordered save")
	}
	select {
	case done := <-a.results:
		done()
	case <-time.After(8 * time.Second):
		t.Fatal("timed out waiting for save")
	}
	if !a.home || a.homeUI.saving || d.Dirty {
		t.Fatal("Library did not open after a successful save")
	}
	got, err := document.OpenFile(a.path)
	if err != nil || len(got.Pages) != 2 {
		t.Fatalf("saved notebook not readable: %v", err)
	}
}

func TestReaderPopoverPredictiveBackIsNonDestructive(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	a.showPages = true
	if a.backDestination() != backReaderPopover {
		t.Fatal("Pages did not own a Back destination")
	}
	g := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(), Constraints: layout.Exact(image.Pt(1024, 700))}
	a.cv.Zoom = 1.4
	for _, progress := range []float32{.4, -.7, 0} {
		g.Ops.Reset()
		backGesture{progress: progress}.apply(a, backReaderPopover)
		if a.drawReaderBackPreview(g) != (progress != 0) || !a.showPages || a.home || a.cv.Zoom != 1.4 {
			t.Fatalf("popover changed during preview at %v", progress)
		}
	}
	backGesture{commit: true}.apply(a, backReaderPopover)
	if a.showPages || a.home || a.cv.Zoom != 1.4 {
		t.Fatal("did not land at the same reader view")
	}
}
