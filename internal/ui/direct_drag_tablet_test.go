//go:build tabletpreview

package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// A list can either own the first touch or need to request it from the
// router. Both routes must ignore tap jitter, then track the finger exactly.
func TestTabletDirectDrag(t *testing.T) {
	for _, page := range []string{"Home", "Settings", "Notebook Settings"} {
		t.Run(page, func(t *testing.T) {
			k := newPaletteApp(t)
			k.home = page != "Notebook Settings"
			k.cfg.HomeTourDone = true
			list := &k.settingsUI.list
			if page == "Home" {
				list = &k.homeUI.list
				for i := range 24 {
					name := fmt.Sprintf("Note %d", i)
					k.homeUI.notes = append(k.homeUI.notes, &noteInfo{name: name, path: name + ".dott", loaded: true})
				}
				k.homeUI.all = k.homeUI.notes
			} else {
				k.openSettings()
			}

			now := time.Now()
			var ops op.Ops
			height := 1440
			if page == "Settings" {
				height = 1250 // the selected category has less content than the old all-settings page
			}
			frame := func() {
				now = now.Add(8 * time.Millisecond)
				ops.Reset()
				gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2.5, PxPerSp: 2.5},
					Now: now, Constraints: layout.Exact(image.Pt(2400, height)), Source: k.r.Source()}
				k.layout(gtx)
				k.r.Frame(&ops)
			}
			frame()
			frame()
			var stamp time.Duration
			send := func(kind pointer.Kind, dy int) {
				stamp += 8 * time.Millisecond
				k.r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1,
					Time: stamp, Position: f32.Pt(1300, 1030-float32(dy))})
				frame()
			}

			send(pointer.Press, 0)
			send(pointer.Move, 2)
			if list.Position.Offset != 0 {
				t.Fatal("tap jitter moved list")
			}
			for dy := 15; dy <= 90; dy += 15 {
				send(pointer.Move, dy)
				if list.Position.Offset != dy {
					t.Fatalf("finger moved %d px, list at %+v", dy, list.Position)
				}
			}
			send(pointer.Move, 91)
			if list.Position.Offset != 91 {
				t.Fatal("a slow drag stopped tracking the finger")
			}
			send(pointer.Move, 90)
			// A stationary finger stops producing Move events.
			stamp += 220 * time.Millisecond
			now = now.Add(220 * time.Millisecond)
			send(pointer.Release, 90)
			for range 4 {
				frame()
			}
			if list.Position.Offset != 90 {
				t.Fatalf("held release flung list: %+v", list.Position)
			}

			send(pointer.Press, 0)
			for dy := 10; dy <= 40; dy += 10 {
				send(pointer.Move, dy)
			}
			send(pointer.Release, 40)
			frame()
			if list.Position.First == 0 && list.Position.Offset <= 130 {
				t.Fatalf("fresh fling did not move: %+v", list.Position)
			}
		})
	}
}
