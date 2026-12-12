//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"dot/internal/settings"
)

func TestTabletSettingsSliderTouch(t *testing.T) {
	for _, row := range []string{"Pressure sensitivity", "Stabiliser"} {
		for _, action := range []string{"tap", "drag", "scroll", "diagonal scroll", "cancel"} {
			for _, id := range []pointer.ID{0, 1} {
				t.Run(row+"/"+action, func(t *testing.T) {
					t.Setenv("XDG_CONFIG_HOME", t.TempDir())
					k := newPaletteApp(t)
					k.home = true
					k.cfg.HomeTourDone = true
					k.applySettings()
					k.openSettings()
					s := &k.settingsUI
					s.find, s.jump = row, true
					var ops op.Ops
					frame := func() { k.fullFrame(&ops, image.Pt(2400, 1170), 2.5) }
					frame()
					frame()
					frame()
					// Start inside the slider track, above the current slider value.
					b := settingsSemanticBounds(&k.r, row)
					if b.Empty() {
						t.Fatal("slider not visible: " + row)
					}
					x, y := float32(b.Min.X+b.Dx()*3/4), float32(b.Min.Y+b.Dy()/2)
					slider, value := &k.sensF, &k.cv.Ink.Sensitivity
					loaded := func() float32 { return settings.Load().Sensitivity }
					if row == "Stabiliser" {
						slider, value = &k.smoothF, &k.cv.Ink.Smoothing
						loaded = func() float32 { return settings.Load().Smoothing }
					}
					i := 0
					send := func(kind pointer.Kind, dx, dy float32) {
						i++
						k.r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: id, Time: time.Duration(i) * 16 * time.Millisecond, Position: f32.Pt(x+dx, y-dy)})
						frame()
					}
					before := *value
					oldOffset := s.list.Position.Offset
					send(pointer.Press, 0, 0)
					if !slider.Dragging() {
						t.Fatalf("missed slider at %v,%v", x, y)
					}
					switch action {
					case "scroll", "diagonal scroll":
						dx := float32(0)
						if action == "diagonal scroll" {
							dx = -18
						}
						send(pointer.Move, dx, 50)
						send(pointer.Move, dx, 90)
						send(pointer.Move, dx, 120)
						send(pointer.Release, dx, 120)
						frame()
						if s.list.Position.Offset <= oldOffset {
							t.Fatal("expected a scroll")
						}
					case "tap":
						send(pointer.Release, 0, 0)
					case "drag":
						send(pointer.Move, -40, 0)
						send(pointer.Move, -170, 0)
						if *value >= before {
							t.Fatal("horizontal slider lost live updates")
						}
						send(pointer.Release, -170, 0)
					case "cancel":
						send(pointer.Cancel, 0, 0)
					}
					frame()
					if slider.Dragging() {
						t.Fatal("slider stuck in a drag")
					}
					if action == "drag" || action == "tap" {
						if *value == before || loaded() != *value {
							t.Fatalf("interaction didn't save: before=%v current=%v saved=%v", before, *value, loaded())
						}
					} else if *value != before || loaded() != before {
						t.Fatalf("accidental slider edit: before=%v current=%v saved=%v", before, *value, loaded())
					}
				})
			}
		}
	}
}
