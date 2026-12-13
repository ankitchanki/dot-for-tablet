//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func TestTabletSettingsHoverDoesNotActivate(t *testing.T) {
	for _, home := range []bool{true, false} {
		for _, pen := range []bool{true, false} {
			name := "notebook/mouse"
			if home {
				name = "home/mouse"
			}
			if pen {
				name += "/pen-mapping"
			}
			t.Run(name, func(t *testing.T) {
				t.Setenv("XDG_CONFIG_HOME", t.TempDir())
				a, r, frame := tabletSettingsFrame(t, image.Pt(2400, 1440), home)
				s := &a.settingsUI
				id := pointer.ID(1)
				if pen {
					id |= 0x8000
				}
				at := func(label string) f32.Point {
					b := settingsSemanticBounds(r, label)
					if b.Empty() {
						t.Fatalf("no control %q", label)
					}
					p := b.Min.Add(b.Size().Div(2))
					return f32.Pt(float32(p.X), float32(p.Y))
				}
				hover := func(p f32.Point) {
					r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: id, PenHover: pen, Position: p})
					frame()
				}
				tap := func(p f32.Point) {
					for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
						var buttons pointer.Buttons
						if kind == pointer.Press {
							buttons = pointer.ButtonPrimary
						}
						r.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, PointerID: 1, Buttons: buttons, PenContact: pen, Position: p})
						frame()
					}
					frame()
				}
				cfg := a.cfg.PenDock
				p := at("PenDock")
				hover(p)
				if s.hover.target.row.name != "PenDock" || a.cfg.PenDock != cfg {
					t.Fatalf("hover state %+v, enabled=%v", s.hover, a.cfg.PenDock)
				}
				hover(f32.Pt(-1, -1))
				if s.hover.target != (settingsHoverTag{}) {
					t.Fatalf("stale hover: %+v", s.hover)
				}
				hover(p)
				tap(p)
				if a.cfg.PenDock == cfg {
					t.Fatal("tap did not reach existing switch")
				}
				if s.split {
					initial := s.section
					p := at("About")
					hover(p)
					if !s.hover.target.category || s.hover.target.row.name != "About" || s.section != initial {
						t.Fatalf("category hover=%+v, section=%d", s.hover, s.section)
					}
					tap(p)
					if s.section == initial {
						t.Fatal("category tap not applied")
					}
				}
			})
		}
	}
}
