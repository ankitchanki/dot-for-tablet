//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

// CPU-only input and layout using the Home sidebar and the Settings list.
// The app window, GPU and presentation are intentionally outside this test.
func BenchmarkTabletSettingsDrag(b *testing.B) {
	k := newKeyApp(b, document.New())
	k.results, k.isPane = make(chan func(), 64), true
	k.cfg.NoUpdateCheck, k.cfg.NoFocusHint, k.cfg.HomeTourDone = true, true, true
	k.home = true
	k.openSettings()
	var ops op.Ops
	var elapsed time.Duration
	now := time.Now()
	frame := func(kind pointer.Kind, dy int) {
		elapsed += time.Second / 90
		if kind != 0 {
			k.r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1, Time: elapsed, Position: f32.Pt(570, float32(2500-dy))})
		}
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2.5, PxPerSp: 2.5}, Now: now.Add(elapsed), Constraints: layout.Exact(image.Pt(1800, 2880)), Source: k.r.Source()}
		k.layout(gtx)
		k.r.Frame(&ops)
	}
	for range 40 {
		frame(0, 0)
	}
	frame(pointer.Press, 0)
	frame(pointer.Move, 30)
	if k.settingsUI.list.Position.Offset == 0 {
		b.Fatal("swipe did not reach settings")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		step := i % 120
		if step > 60 {
			step = 120 - step
		}
		frame(pointer.Move, 30+step*32)
	}
}

func TestTabletSettingsDragWake(t *testing.T) {
	previous := motionOff
	motionOff = true
	defer func() { motionOff = previous }()
	a, r, frame := tabletSettingsFrame(t, image.Pt(1800, 2880), true)
	for range 4 {
		frame()
		r.WakeupTime()
	}
	event := func(kind pointer.Kind, dy int, stamp time.Duration) {
		r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(400, float32(2100-dy)), Time: stamp})
		if at, ok := r.WakeupTime(); !ok || !at.IsZero() {
			t.Fatal("incoming event did not request its first frame")
		}
		frame()
	}
	event(pointer.Press, 0, 0)
	r.WakeupTime()
	for i := 1; i <= 5; i++ {
		event(pointer.Move, i*30, time.Duration(i)*11*time.Millisecond)
		if a.settingsUI.list.Position.Offset != i*30 {
			t.Fatalf("drag %d not applied immediately: %+v", i, a.settingsUI.list.Position)
		}
		if at, ok := r.WakeupTime(); !ok || !at.IsZero() {
			t.Errorf("drag %d dropped the next display pulse", i)
		}
	}
	frame()
	if at, ok := r.WakeupTime(); ok && at.IsZero() {
		t.Fatal("holding a still finger spins the list")
	}
	event(pointer.Release, 150, 350*time.Millisecond)
	frame()
	if at, ok := r.WakeupTime(); ok && at.IsZero() {
		t.Fatal("stationary release kept drawing")
	}
}

// Culling one row must not drop the containing card, move the remaining
// controls, shift the search target or permanently cache input handlers.
func TestTabletSettingsPartialCardRows(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	s := &a.settingsUI
	s.measure.rows = map[settingsRowID]int{}
	s.find = "middle"
	var calls [3]int
	g := group{name: "Sample", icon: gHome}
	for i, name := range []string{"first", "middle", "last"} {
		g.rows = append(g.rows, setting{name: name, about: "Information", control: func(gtx C) D {
			calls[i]++
			return D{Size: image.Pt(100, 135)}
		}})
	}
	var ops op.Ops
	frame := func(from, to int) D {
		ops.Reset()
		calls = [3]int{}
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(), Constraints: layout.Constraints{Max: image.Pt(750, 3000)}}
		return a.settingsGroup(gtx, g, 0, from, to)
	}
	full := frame(0, 0)
	y := s.findY
	if calls != [3]int{1, 1, 1} || y <= 0 {
		t.Fatalf("initial measure: calls=%v y=%d", calls, y)
	}
	s.findY = -1
	if got := frame(y+1, y+100); got.Size != full.Size || calls != [3]int{0, 1, 0} || s.findY != y {
		t.Fatalf("middle viewport: size=%v want=%v calls=%v y=%d", got.Size, full.Size, calls, s.findY)
	}
	if got := frame(0, y-2); got.Size != full.Size || calls != [3]int{1, 0, 0} || s.findY != y {
		t.Fatalf("first viewport: size=%v want=%v calls=%v y=%d", got.Size, full.Size, calls, s.findY)
	}
	if got := frame(0, 0); got.Size != full.Size || calls != [3]int{1, 1, 1} {
		t.Fatalf("force remeasure: %+v %v", got, calls)
	}
}

// A dynamic Writing row can change all following offsets. Even when it is
// off screen, remeasure the columns before skipping any of their rows.
func TestTabletSettingsPenDockRemeasures(t *testing.T) {
	a, _, frame := tabletSettingsFrame(t, image.Pt(1800, 2880), true)
	s := &a.settingsUI
	s.find, s.findY = "Reset settings", -1
	frame()
	if s.findY != -1 {
		t.Fatal("expected final group to begin offscreen")
	}
	a.cfg.PenDock = !a.cfg.PenDock
	frame()
	if s.findY <= 0 || s.measure.key.penDock != a.cfg.PenDock {
		t.Fatal("PenDock toggle reused outdated Settings heights")
	}
}
