//go:build tabletpreview

package ui

import (
	"image"
	"strings"
	"testing"

	"dot/internal/document"
	"dot/internal/settings"
	"gioui.org/io/input"
)

func circletControl(r *input.Router, name string) image.Rectangle {
	for _, n := range r.AppendSemantics(nil) {
		if (n.Desc.Description == name || n.Desc.Label == name) && n.Desc.Gestures&input.ClickGesture != 0 {
			return n.Desc.Bounds
		}
	}
	return image.Rectangle{}
}

func TestTabletPenDockCircletOptInAndOneTap(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defaultLaunch := launchCirclet
	t.Cleanup(func() { launchCirclet = defaultLaunch })
	var calls int
	active := true
	launchCirclet = func() bool { calls++; return active }
	a := newKeyApp(t, document.NewPDFDocument("", [][2]float32{{595, 842}})).App
	a.cfg.PenDock = true
	const preference = "Circle to Search shortcut"
	const icon = "Circle to Search via Circlet"
	var prefs input.Router
	setFrame, toggle := penDockTestFramesWithRouter(&prefs, image.Pt(900, 400), func(g C) {
		a.penDockSettingsClicks(g)
		g.Constraints.Min = image.Point{}
		rows := a.penDockFollowRows(nil)
		if len(rows) != 2 || rows[1].name != preference {
			t.Fatalf("missing optional Writing setting: %+v", rows)
		}
		rows[1].control(g)
	})
	var dock input.Router
	frame, tap := penDockTestFramesWithRouter(&dock, image.Pt(900, 680), func(g C) {
		a.penDockView(g)
	})
	if !circletControl(&dock, icon).Empty() || a.cfg.PenDockCirclet || calls != 0 {
		t.Fatal("shortcut must start disabled and do no work in background")
	}
	r := circletControl(&prefs, preference)
	if r.Empty() {
		t.Fatal("no reachable Settings toggle")
	}
	toggle(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	frame()
	r = circletControl(&dock, icon)
	if !a.cfg.PenDockCirclet || !settings.Load().PenDockCirclet || r.Empty() {
		t.Fatalf("toggle did not persist or expose action: cfg=%v saved=%v icon=%v rail=%v toast=%q switch=%v", a.cfg.PenDockCirclet, settings.Load().PenDockCirclet, r, a.penDock.railRect, a.toast, circletControl(&prefs, preference))
	}
	before, bounds := a.cv.Tool, a.penDock.railRect
	tap(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	if calls != 1 || a.doc.Dirty || a.hist.CanUndo() ||
		a.cv.Tool != before || a.penDock.railRect != bounds || a.cv.Current() != 0 || a.toast != "" {
		t.Fatalf("tap did not hand off exactly once without changing the reader: %d %s", calls, a.toast)
	}
	active = false
	tap(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	if calls != 2 || !strings.Contains(a.toast, "Circlet Lite is installed") || a.doc.Dirty {
		t.Fatal("missing or disabled companion didn't leave reader unchanged with an explanation")
	}
	setFrame()
	r = circletControl(&prefs, preference)
	toggle(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	frame()
	if settings.Load().PenDockCirclet || !circletControl(&dock, icon).Empty() {
		t.Fatal("disabling the shortcut should hide it and persist")
	}
}

func TestTabletPenDockCircletDoesNotCrowdShortPane(t *testing.T) {
	defaultLaunch := launchCirclet
	t.Cleanup(func() { launchCirclet = defaultLaunch })
	launchCirclet = func() bool { t.Fatal("unexpected activity launch"); return false }
	a := newKeyApp(t, document.New()).App
	a.cfg.PenDock, a.cfg.PenDockCirclet = true, true
	var r input.Router
	penDockTestFramesWithRouter(&r, image.Pt(300, 275), func(g C) { a.penDockView(g) })
	if a.penDock.railRect.Empty() || !circletControl(&r, "Circle to Search via Circlet").Empty() {
		t.Fatal("core tools should remain when the optional action won't fit")
	}
}
