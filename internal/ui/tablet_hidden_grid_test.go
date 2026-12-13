//go:build tabletpreview

package ui

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/layout"

	"dot/internal/document"
)

func TestTabletSettingsSkipsHiddenGridClicks(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	a.home = true
	a.openSettings()
	h := &a.homeUI
	n := &noteInfo{path: "note.dott", name: "note", loaded: true}
	h.notes, h.all = []*noteInfo{n}, []*noteInfo{n}
	frame, _ := penDockTestFrames(image.Pt(1280, 800), func(g C) { a.homeClicks(g) })
	n.renameBtn.Click()
	frame()
	if h.renaming != nil {
		t.Fatal("Settings polled a hidden notebook")
	}
	// Clear the synthetic click before showing the grid.
	n.renameBtn.Clicked(C{})
	h.avatarBtn.Click()
	frame()
	if h.avatarMenu {
		t.Fatal("tablet profile picture menu is still reachable")
	}
}

func BenchmarkTabletSettingsWithNotebooks(b *testing.B) {
	for _, n := range []int{0, 120, 500} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			a := newKeyApp(b, document.New()).App
			a.home = true
			a.openSettings()
			for i := 0; i < n; i++ {
				a.homeUI.all = append(a.homeUI.all, &noteInfo{path: fmt.Sprintf("%d.dott", i), loaded: true})
			}
			a.homeUI.notes = a.homeUI.all
			frame, _ := penDockTestFrames(image.Pt(960, 576), func(g C) { a.settingsClicks(g); a.homeClicks(g); a.homeView(g) })
			for range 30 {
				frame()
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a.settingsUI.list.Position = layout.Position{First: 1, Offset: i % 120 * 6}
				frame()
			}
		})
	}
}
