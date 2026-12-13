//go:build tabletpreview

package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestTabletHomeHorizontalToolbarAndSingleCreate(t *testing.T) {
	for _, w := range []int{275, 360, 768, 1280} {
		a := newSharedApp(t)
		a.home = true
		a.path = "open.dott"
		var router input.Router
		var ops op.Ops
		g := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: router.Source(), Constraints: layout.Exact(image.Pt(w, 660))}
		a.homeView(g)
		h := &a.homeUI
		if h.geo["new"] != h.geo["open"] || h.geo["new"] != h.geo["pdf"] {
			t.Fatal("separate import anchors remain")
		}
		last := image.Rectangle{}
		y := h.geo["new"].Min.Y
		for _, k := range []string{"new", "notebooks", "templates", "back", "theme", "settings-shortcut"} {
			r := h.geo[k]
			if r.Empty() || r.Min.Y != y || r.Min.X < last.Max.X || r.Max.X > w {
				t.Fatalf("width %d: %s outside horizontal row: %v after %v", w, k, r, last)
			}
			last = r
		}
		h.tabletActions.plus.Click()
		if !a.tabletHomeActionClicks(g) || !h.tabletActions.menu {
			t.Fatal("did not open plus menu")
		}
		a.tabletHomeActionMenu(g)
		h.tabletActions.create.Click()
		if a.tabletHomeActionClicks(g) || h.tabletActions.menu || !h.newBtn.Clicked(g) {
			t.Fatal("did not forward New notebook")
		}
		h.tabletActions.plus.Click()
		a.tabletHomeActionClicks(g)
		h.tabletActions.importFile.Click()
		if a.tabletHomeActionClicks(g) || h.tabletActions.menu || !h.openBtn.Clicked(g) {
			t.Fatal("did not forward Import")
		}
	}
}

func TestTabletProfileAbsentFromSettingsAndSearch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newSharedApp(t)
	a.home = true
	var router input.Router
	frame, tap := penDockTestFramesWithRouter(&router, image.Pt(1280, 800), func(g C) {
		a.settingsClicks(g)
		a.homeClicks(g)
		a.homeView(g)
	})
	frame()
	if !tabletNamedControl(&router, "Profile picture").Empty() || !tabletNamedControl(&router, "Change picture").Empty() {
		t.Fatal("profile control is visible on tablet Home")
	}
	settings := a.homeUI.geo["settings-shortcut"]
	if settings.Empty() {
		t.Fatal("removed Settings with the profile control")
	}
	at := settings.Min.Add(settings.Size().Div(2))
	tap(at.X, at.Y)
	frame()
	if !a.settingsUI.on || !tabletNamedControl(&router, "Profile").Empty() {
		t.Fatal("tablet Settings failed to open or still has a Profile section")
	}
	for _, item := range a.paletteAll() {
		if strings.EqualFold(item.label, "Profile picture") {
			t.Fatal("Search still offers a dead Profile picture action")
		}
	}
}
