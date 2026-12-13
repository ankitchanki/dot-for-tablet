//go:build tabletpreview

package ui

import (
	"dot/internal/document"
	"gioui.org/io/input"
	"image"
	"testing"
)

func TestTabletHardwareShortcutControlsFollowInputPresence(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	a.home = false
	r := new(input.Router)
	frame, _ := penDockTestFramesWithRouter(r, image.Pt(1000, 500), func(g C) { a.findBar(g) })
	for i, tc := range []struct{ k, m bool }{{false, false}, {true, false}, {false, true}, {false, false}} {
		restore := setTabletInputPresenceForTest(tc.k, tc.m)
		want := tc.k || tc.m
		frame()
		if (keyLabel(actUndo) != "") != want || menuItemShown(12) != want || tabletSettingHidden("Keyboard shortcuts") == want || menuItemShown(2) {
			t.Fatalf("case %d incorrect shortcut presentation for keyboard=%v mouse=%v", i, tc.k, tc.m)
		}
		hasPalette := false
		for _, item := range a.paletteAll() {
			if item.label == "Keyboard shortcuts" {
				hasPalette = true
				break
			}
		}
		if hasPalette != want {
			t.Fatalf("case %d shortcut found through search with wrong presence", i)
		}
		name := "Next"
		if want {
			name = "Next  Enter"
		}
		if tabletNamedControl(r, name).Empty() {
			t.Fatalf("case %d did not show %q", i, name)
		}
		a.openShortcuts()
		if want && !a.showHelp {
			t.Fatal("device-connected shortcut sheet unavailable")
		}
		if !want && a.showHelp {
			defer restore()
			// A running sheet closes naturally on the next render after unplug.
			render, _ := penDockTestFrames(image.Pt(1000, 500), func(g C) { a.shortcutsSheet(g) })
			render()
			if a.showHelp {
				t.Fatal("disconnect left the keyboard sheet open")
			}
			continue
		}
		restore()
	}
}

func TestTabletHexCanApplyWithoutEnter(t *testing.T) {
	restore := setTabletInputPresenceForTest(false, false)
	defer restore()
	a := newKeyApp(t, document.New()).App
	cp := newColorPicker()
	r := new(input.Router)
	frame, _ := penDockTestFramesWithRouter(r, image.Pt(240, 380), func(g C) { cp.Layout(g, a.th, true) })
	frame()
	if tabletNamedControl(r, "Apply hex color").Empty() {
		t.Fatal("touch-only color input lost its apply button")
	}
	cp.hex.SetText("#AB3421")
	cp.applyHex.Click()
	frame()
	if c := cp.Color(); c.R != 171 || c.G != 52 || c.B != 33 {
		t.Fatalf("touch apply did not use the typed hex: %v", c)
	}
}
