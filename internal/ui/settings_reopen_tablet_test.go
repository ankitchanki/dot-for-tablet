//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func TestTabletSettingsReopenAfterFling(t *testing.T) {
	for _, home := range []bool{true, false} {
		name := "notebook"
		if home {
			name = "home"
		}
		t.Run(name, func(t *testing.T) {
			a, r, frame := tabletSettingsFrame(t, image.Pt(2400, 980), home)
			s := &a.settingsUI
			send := func(k pointer.Kind, i int) {
				r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 1, Time: time.Duration(1+i) * 16 * time.Millisecond, Position: f32.Pt(900, 760-float32(i)*53)})
				frame()
			}
			send(pointer.Press, 0)
			for i := 1; i <= 5; i++ {
				send(pointer.Move, i)
			}
			send(pointer.Release, 5)
			before := s.list.Position
			frame()
			if before == s.list.Position {
				t.Fatal("test needs an active fling")
			}
			route := a.backDestination()
			backGesture{commit: true}.apply(a, route)
			if s.on || s.over {
				t.Fatal("settings did not close")
			}
			a.openSettings()
			for i := 0; i < 5; i++ {
				frame()
				p := s.list.Position
				if p.First != 0 || p.Offset != 0 {
					t.Fatalf("old fling moved reopened settings on frame %d: %+v", i, p)
				}
			}
		})
	}
}
