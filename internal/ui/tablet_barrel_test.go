//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/settings"
)

func TestTabletBarrelNativeGestureRecognition(t *testing.T) {
	start := time.Now()
	event := func(k, b, dev int, ms int64) barrelEvent {
		return barrelEvent{k, b, dev, ms, start.Add(time.Duration(ms) * time.Millisecond), image.Point{}}
	}
	r := barrelRecognizer{}
	if got := r.update(event(barrelPress, 32, 4, 0), true); got != 0 {
		t.Fatal("press fired")
	}
	if got := r.update(event(barrelRelease, 32, 4, 35), true); got != 0 {
		t.Fatal("double mapping lost delay")
	}
	if got, _ := r.expire(start.Add(300 * time.Millisecond)); got != 0 {
		t.Fatal("single fired early")
	}
	if got, _ := r.expire(start.Add(390 * time.Millisecond)); got != 1 {
		t.Fatal("single never fired")
	}
	r.update(event(barrelPress, 32, 4, 400), true)
	r.update(event(barrelRelease, 32, 4, 430), true)
	r.update(event(barrelPress, 32, 4, 540), true)
	if got := r.update(event(barrelRelease, 32, 4, 580), true); got != 2 {
		t.Fatal("no double tap")
	}
	if got, _ := r.expire(start.Add(time.Second)); got != 0 {
		t.Fatal("double also fired single")
	}
	r.update(event(barrelPress, 32, 4, 800), true)
	if got := r.update(event(barrelRelease, 32, 4, 1040), true); got != 0 || !r.single.at.IsZero() {
		t.Fatal("held erase treated as click")
	}
	r.update(event(barrelPress, 32, 4, 1100), true)
	r.update(event(barrelRelease, 32, 4, 1180), true)
	r.update(event(barrelCancel, 0, 4, 1200), true)
	if got, _ := r.expire(start.Add(2 * time.Second)); got != 0 {
		t.Fatal("touch did not cancel pending tap")
	}
	r.update(event(barrelPress, 32, 4, 1300), true)
	if got := r.update(event(barrelRelease, 32, 9, 1345), true); got != 0 || !r.single.at.IsZero() {
		t.Fatal("matched another pen's release")
	}
	r.update(event(barrelPress, 32, 4, 1400), false)
	if got := r.update(event(barrelRelease, 32, 4, 1440), false); got != 1 {
		t.Fatal("single-only shortcut should not wait")
	}
}

func TestTabletBarrelOptionalAndScopedToCurrentNotebook(t *testing.T) {
	seen := tabletBarrelInbox.seen.Swap(false)
	t.Cleanup(func() {
		tabletBarrelInbox.seen.Store(seen)
		tabletBarrelInbox.armed.Store(false)
		clearPendingBarrelTest()
	})
	clearPendingBarrelTest()
	k := newPaletteApp(t)
	a := k.App
	if rows := a.tabletBarrelSettingsRows(nil); len(rows) != 2 || a.tabletDoubleAction() != "quick" {
		t.Fatal("quick tools or its settings are missing")
	}
	tabletBarrelInbox.seen.Store(true)
	if rows := a.tabletBarrelSettingsRows(nil); len(rows) != 2 {
		t.Fatal("bindings unavailable after detecting a stylus button")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a.barrelUI.tapButtons[0][1].Click()
	a.tabletBarrelSettingsClicks(C{})
	if a.cfg.StylusSingleTap != "eraser" || settings.Load().StylusSingleTap != "eraser" {
		t.Fatal("setting did not persist")
	}
	a.home = false
	a.cv.SetTool(canvas.Highlighter)
	g := C{Now: time.Now()}
	a.pollTabletBarrel(g) // bind to the current document
	goTap := func() {
		tabletBarrelInbox.events <- barrelEvent{barrelPress, 32, 4, 100, g.Now, image.Point{}}
		tabletBarrelInbox.events <- barrelEvent{barrelRelease, 32, 4, 125, g.Now.Add(25 * time.Millisecond), image.Point{}}
		g.Now = g.Now.Add(27 * time.Millisecond)
		a.pollTabletBarrel(g)
	}
	goTap()
	if a.cv.Tool != canvas.Eraser {
		t.Fatal("valid native shortcut didn't switch tools")
	}
	goTap()
	if a.cv.Tool != canvas.Highlighter {
		t.Fatal("didn't restore previous tool")
	}
	tabletBarrelInbox.events <- barrelEvent{barrelPress, 32, 4, 100, g.Now, image.Point{}}
	tabletBarrelInbox.events <- barrelEvent{barrelRelease, 32, 4, 125, g.Now.Add(25 * time.Millisecond), image.Point{}}
	a.doc = document.New()
	g.Now = g.Now.Add(27 * time.Millisecond)
	a.pollTabletBarrel(g)
	if a.cv.Tool != canvas.Highlighter {
		t.Fatal("shortcut escaped to a different document")
	}
	a.settingsUI.over = true
	goTap()
	if a.cv.Tool != canvas.Highlighter {
		t.Fatal("shortcut fired over settings")
	}
}

func clearPendingBarrelTest() {
	for {
		select {
		case <-tabletBarrelInbox.events:
		default:
			return
		}
	}
}
