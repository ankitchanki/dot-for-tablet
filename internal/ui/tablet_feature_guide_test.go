//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
	"dot/internal/settings"
)

func TestTabletFeatureGuideWelcomeDismissReplayAndBack(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	previousMotion := motionOff
	t.Cleanup(func() { motionOff = previousMotion })
	motionOff = true
	a := newKeyApp(t, document.New()).App
	a.cfg.HomeTourDone, a.cfg.TourDone = false, false
	a.cfg.NoUpdateCheck = true
	a.cfg.PenDock = false
	a.home, a.winTitle = true, "Home — dot!"
	original := a.doc
	var r input.Router
	var ops op.Ops
	now := time.Now()
	viewport := image.Pt(1080, 760)
	frame := func() {
		ops.Reset()
		now = now.Add(20 * time.Millisecond)
		gtx := C{Ops: &ops, Source: r.Source(), Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(viewport)}
		a.layout(gtx)
		r.Frame(&ops)
	}
	tap := func(label string) {
		t.Helper()
		b := settingsSemanticBounds(&r, label)
		if label == "Settings" {
			b = a.homeRect("settings-shortcut")
		}
		if b.Empty() {
			t.Fatalf("missing tap target %q", label)
		}
		p := b.Min.Add(b.Size().Div(2))
		for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
			r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(float32(p.X), float32(p.Y))})
			frame()
		}
		frame()
	}
	frame()
	if a.featureGuide.open || a.tourUI.on || !a.offerTabletFeatureGuide() {
		t.Fatal("fresh launch should offer the guide, not open or block the Library")
	}
	tap("Feature guide")
	if !a.featureGuide.open || !settings.Load().TabletGuideSeen || a.offerTabletFeatureGuide() {
		t.Fatal("welcome guide did not open or persist its seen state")
	}
	if a.cfg.PenDock || a.doc != original || a.doc.Edits != 0 {
		t.Fatal("guide changed pen or notebook")
	}
	if a.backDestination() != backFeatureGuide || a.backShift != 0 {
		t.Fatal("Android Back will not dismiss the guide")
	}
	(backGesture{commit: true}).apply(a, backFeatureGuide)
	frame()
	if a.featureGuide.open || a.tourUI.on || !a.home {
		t.Fatal("Back did not return to the same Library")
	}
	tap("Settings")
	tap("App & help")
	tap("Open guide")
	if !a.featureGuide.open || a.featureGuide.list.Position.First != 0 {
		t.Fatal("Settings replay did not reopen the same guide at its start")
	}
	viewport = image.Pt(430, 400)
	frame()
	for range 5 {
		r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(210, 210), Scroll: f32.Pt(0, 180)})
		frame()
	}
	if a.featureGuide.list.Position.First < 2 {
		t.Fatalf("short-screen guide didn't scroll: %+v", a.featureGuide.list.Position)
	}
	tap("Close guide")
	if a.featureGuide.open || !a.settingsUI.on || !a.home || a.doc != original {
		t.Fatal("Close did not return to Settings or changed the notebook")
	}
	a.openTabletFeatureGuide()
	frame()
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	if a.featureGuide.open || !a.settingsUI.on {
		t.Fatal("Escape did not close only the guide")
	}
}

func TestTabletFeatureGuideNotNowAndPriorPrefs(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newKeyApp(t, document.New()).App
	a.cfg.TourDone = false
	a.home = true
	var r input.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		g := C{Ops: &ops, Source: r.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(640, 160))}
		a.homeClicks(g)
		if a.offerTabletFeatureGuide() {
			a.tabletFeatureWelcome(g)
		}
		r.Frame(&ops)
	}
	frame()
	b := settingsSemanticBounds(&r, "Not now")
	if b.Empty() {
		t.Fatal("missing Not now action")
	}
	p := b.Min.Add(b.Size().Div(2))
	for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
		r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(float32(p.X), float32(p.Y))})
		frame()
	}
	frame()
	if a.featureGuide.open || a.offerTabletFeatureGuide() || !settings.Load().TabletGuideSeen || settings.Load().HomeTourDone {
		t.Fatal("Not now opened the guide or failed to persist independently")
	}
	a.cfg.TabletGuideSeen, a.cfg.HomeTourDone = false, true
	if a.offerTabletFeatureGuide() {
		t.Fatal("existing users who took the old tour shouldn't be prompted again")
	}
	a.openTabletFeatureGuide()
	if !a.featureGuide.open {
		t.Fatal("a legacy tour preference must not disable replay")
	}
}
