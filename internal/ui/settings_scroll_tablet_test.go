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
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

// Use the same Settings list and gesture router as the tablet, without
// requiring a GPU. The benchmark covers Go layout and input, not GPU time.
func tabletSettingsFrame(t testing.TB, size image.Point, home bool) (*App, *input.Router, func()) {
	t.Helper()
	a := newKeyApp(t, document.New()).App
	a.home = home
	a.openSettings()
	var r input.Router
	var ops op.Ops
	now := time.Now()
	frame := func() {
		ops.Reset()
		now = now.Add(16 * time.Millisecond)
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2.5, PxPerSp: 2.5}, Now: now, Constraints: layout.Exact(size), Source: r.Source()}
		a.settingsClicks(gtx)
		if home {
			a.settingsView(gtx)
		} else {
			a.settingsOver(gtx)
		}
		r.Frame(&ops)
	}
	frame()
	return a, &r, frame
}

func TestTabletSettingsScroll(t *testing.T) {
	for _, tc := range []struct {
		name string
		size image.Point
		home bool
	}{
		{"portrait", image.Pt(1440, 2280), true},
		{"landscape", image.Pt(2400, 1440), true},
		{"over notebook", image.Pt(2400, 1440), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, r, frame := tabletSettingsFrame(t, tc.size, tc.home)
			// A swipe beginning on the labels must scroll rather than activate a control.
			startY := float32(tc.size.Y) * .8
			event := func(kind pointer.Kind, i int) {
				r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(float32(tc.size.X)*.24, startY-float32(i)*60), Time: time.Duration(i+1) * 16 * time.Millisecond})
				frame()
			}
			event(pointer.Press, 0)
			for i := 1; i <= 10; i++ {
				event(pointer.Move, i)
			}
			event(pointer.Release, 10)
			s := &a.settingsUI
			if p := s.list.Position; p.First == 0 && p.Offset <= 0 {
				t.Fatalf("swipe did not scroll: %+v", p)
			}
			if tc.home != s.on || tc.home == s.over || !s.resetBy.IsZero() {
				t.Fatal("swipe triggered a Settings action")
			}
		})
	}
}

func BenchmarkTabletSettingsScroll(b *testing.B) {
	a, _, frame := tabletSettingsFrame(b, image.Pt(1440, 2280), true)
	for range 10 {
		frame()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.settingsUI.list.Position = layout.Position{First: 1, Offset: i % 120 * 12}
		frame()
	}
}

func TestTabletSettingsLeavesHiddenNotebooksAlone(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	a.home = true
	a.openSettings()
	h := &a.homeUI
	n := &noteInfo{path: "sample.dott", name: "sample", loaded: true}
	h.notes, h.all = []*noteInfo{n}, []*noteInfo{n}
	h.search.SetText("sample")
	// The pinned count is changed by notesToShow. Keep it as a sentinel until
	// the notebook grid really is shown, then check it's refreshed on return.
	h.pinned = 1
	var ops op.Ops
	var r input.Router
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}, Now: time.Now(), Constraints: layout.Exact(image.Pt(1200, 800)), Source: r.Source()}
		a.homeView(gtx)
		r.Frame(&ops)
	}
	frame()
	if h.pinned != 1 || h.search.Text() != "sample" {
		t.Fatal("hidden grid was refreshed while viewing Settings")
	}
	a.leavePages()
	frame()
	if h.pinned != 0 || h.search.Text() != "sample" {
		t.Fatal("search or notebook count wasn't restored on return")
	}
}
