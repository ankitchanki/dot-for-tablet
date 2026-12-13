//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
)

// Exercise the real panel, palette and touch routing at both tablet widths.
func TestTabletSettingsViewport(t *testing.T) {
	for _, tc := range []struct {
		name string
		size image.Point
		home bool
	}{
		{"one column", image.Pt(1800, 2880), true},
		{"two columns", image.Pt(2880, 1440), true},
		{"notebook panel", image.Pt(2880, 1800), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, r, frame := tabletSettingsFrame(t, tc.size, tc.home)
			s := &a.settingsUI
			s.find = "Reset settings"
			// Initially the last card is off screen. Do not continue rebuilding
			// its controls just because the first few cards are visible.
			s.findY = -1
			frame()
			if s.findY != -1 {
				t.Fatalf("offscreen row still measured: %d", s.findY)
			}
			// The toolbar's alignment row disappears on side placement, changing
			// the height. The next frame must remeasure even offscreen cards.
			a.cfg.TabletLayout.Edge = "left"
			frame()
			if (!s.split && s.findY <= 0) || (s.split && s.findY != -1) {
				t.Fatal("changing toolbar geometry invalidated the wrong section")
			}
			s.findY = -1
			s.jump = true
			frame()
			if s.jump || s.findY <= 0 {
				t.Fatal("search jump skipped its target")
			}
			s.findY = -1
			frame()
			if s.findY <= 0 || (!s.split && s.list.Position.Offset <= 0) {
				t.Fatalf("jump target invisible: %+v; y=%d", s.list.Position, s.findY)
			}
			// Confirm the same visible button can still receive a real finger tap.
			if tc.home {
				b := settingsSemanticBounds(r, "Reset")
				if b.Empty() {
					t.Fatal("reset control missing from its section")
				}
				p := b.Min.Add(b.Size().Div(2))
				x, y := float32(p.X), float32(p.Y)
				if !s.split {
					x = float32(tc.size.X) - 2.5*(28+16+32)
					y = float32(s.findY-s.list.Position.Offset) + 2.5*28
				}
				for _, k := range []pointer.Kind{pointer.Press, pointer.Release} {
					r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(x, y), Time: time.Millisecond * 30})
					frame()
				}
				if s.resetBy.IsZero() {
					t.Fatalf("tap missed button at %v,%v, list=%+v", x, y, s.list.Position)
				}
			}
			// Return to the top, then jump far past the bottom: Gio corrects the
			// requested offset only after the child is laid out.
			s.list.Position = layout.Position{}
			frame()
			s.findY = -1
			if tc.home && !s.split {
				s.list.Position.First = 1
			}
			s.list.Position.Offset = 100000
			frame()
			if s.findY <= 0 {
				t.Fatal("end overscroll left the final viewport blank")
			}
		})
	}
}

// Culling is by section: as soon as the top of App & help appears, the group
// must participate in layout, even if its last row is still offscreen.
func TestTabletSettingsPartiallyVisibleGroup(t *testing.T) {
	a, _, frame := tabletSettingsFrame(t, image.Pt(2400, 2750), true)
	s := &a.settingsUI
	if _, ok := s.measure.groups["Notifications"]; ok {
		t.Fatal("an empty section left a heading in tablet Settings")
	}
	s.find, s.findY = "Reset settings", -1
	frame()
	if s.findY <= 0 {
		t.Fatalf("partially visible App & help group missing or unexpected fixture geometry: Reset at %d", s.findY)
	}
	for _, item := range a.paletteAll() {
		if item.kind == palSetting && tabletSkips[item.label] {
			t.Errorf("search still offers a hidden row: %q", item.label)
		}
	}
}

func settingsSemanticBounds(r *input.Router, name string) image.Rectangle {
	for _, n := range r.AppendSemantics(nil) {
		if n.Desc.Description == name {
			return n.Desc.Bounds
		}
	}
	return image.Rectangle{}
}

func TestTabletSettingsLandscapeCategoryTap(t *testing.T) {
	a, r, frame := tabletSettingsFrame(t, image.Pt(2400, 1440), true)
	s := &a.settingsUI
	if !s.split || s.measure.groups["Writing"].Y == 0 || s.measure.groups["About"].Y != 0 {
		t.Fatal("landscape laid out more than the selected category")
	}
	if s.measure.rows[settingsRowID{"S Pen & stylus", "Pressure sensitivity"}] <= 0 ||
		s.measure.rows[settingsRowID{"Writing", "Pressure sensitivity"}] != 0 {
		t.Fatal("stylus pressure isn't in the dedicated group")
	}
	b := settingsSemanticBounds(r, "About")
	if b.Empty() {
		t.Fatal("About category missing from rail")
	}
	p := b.Min.Add(b.Size().Div(2))
	for _, k := range []pointer.Kind{pointer.Press, pointer.Release} {
		r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(float32(p.X), float32(p.Y))})
		frame()
	}
	if s.measure.groups["About"].Y == 0 || s.measure.groups["Writing"].Y != 0 {
		t.Fatal("About did not replace the Writing layout")
	}
	if s.measure.groups["Diagnostics"].Y != 0 || s.measure.groups["App & help"].Y != 0 {
		t.Fatal("About incorrectly contains tools or diagnostics")
	}
	for id := range s.measure.rows {
		if id.group == "About" && id.name != "dot for tablet" && id.name != "dot! on GitHub" {
			t.Errorf("non-information row under About: %q", id.name)
		}
	}
}
