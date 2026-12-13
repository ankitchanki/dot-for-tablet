//go:build tabletpreview

package ui

import (
	"dot/internal/settings"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"testing"
	"time"
)

func TestTabletStudyBreakForegroundOnly(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 14, 0, 0, 0, time.UTC)
	var s studyPlannerState
	if next, prompt := s.step(t0, true, 25); prompt || next.Sub(t0) != 25*time.Minute {
		t.Fatal(next, prompt)
	}
	s.pause(t0.Add(15 * time.Minute))
	wake := t0.Add(time.Hour)
	if next, prompt := s.step(wake, true, 25); prompt || next.Sub(wake) != 10*time.Minute {
		t.Fatal(next, prompt)
	}
	if _, prompt := s.step(wake.Add(10*time.Minute), true, 25); !prompt {
		t.Fatal("did not prompt")
	}
	if next, prompt := s.step(wake.Add(11*time.Minute), true, 0); !next.IsZero() || prompt {
		t.Fatal(next, prompt)
	}
}
func TestTabletStudyPlannerDateValidationAndSchedule(t *testing.T) {
	now := time.Date(2026, 12, 12, 17, 0, 0, 0, time.FixedZone("IST", 19800))
	future, err := newStudyReminder("  Mock Test é  ", "2026-12-13 10:00", now)
	if err != nil || future.Title != "Mock Test é" {
		t.Fatal(future, err)
	}
	if _, err := newStudyReminder("X", "2026-12-11 17:00", now); err == nil {
		t.Fatal("accepted past")
	}
	if _, err := newStudyReminder("X", "2026-02-30 17:00", now); err == nil {
		t.Fatal("accepted invalid date")
	}
	due := settings.TestReminder{Title: "Earlier", UnixAt: now.Add(-time.Hour).Unix()}
	d, n := studyReminderSchedule([]settings.TestReminder{future, due}, now)
	if d != due || n.Unix() != future.UnixAt {
		t.Fatal(d, n)
	}
}
func TestTabletStudyPlannerStoresAndRemoves(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newSharedApp(t)
	r := settings.TestReminder{Title: "Practice", UnixAt: time.Now().Add(time.Hour).Unix()}
	if !a.setStudyReminders([]settings.TestReminder{r}) || len(settings.Load().TestReminders) != 1 || settings.Load().TestReminders[0] != r {
		t.Fatal("missing saved reminder")
	}
	if !a.setStudyReminders(nil) || len(settings.Load().TestReminders) != 0 {
		t.Fatal("persisted removed reminder")
	}
	a.studyPlanner.open = true
	if a.backDestination() != backStudyPlanner {
		t.Fatal("back not routed")
	}
	(backGesture{commit: true}).apply(a, backStudyPlanner)
	if a.studyPlannerOpen() {
		t.Fatal("back did not close")
	}
}

func TestTabletStudyPlannerRoutedAddEditRemove(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newSharedApp(t)
	a.studyPlanner.open = true
	var router input.Router
	var ops op.Ops
	now := time.Date(2026, 8, 10, 15, 40, 0, 0, time.Local)
	frame := func() {
		ops.Reset()
		a.studyPlannerPanel(layout.Context{Now: now, Ops: &ops, Source: router.Source(), Constraints: layout.Exact(image.Pt(900, 650)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}})
		router.Frame(&ops)
	}
	tap := func(label string) {
		t.Helper()
		at := tabletNamedControl(&router, label)
		if at.Empty() {
			t.Fatalf("%q not routed", label)
		}
		p := at.Min.Add(at.Size().Div(2))
		for _, k := range []pointer.Kind{pointer.Press, pointer.Release} {
			router.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(float32(p.X), float32(p.Y))})
			frame()
		}
		frame()
	}
	frame()
	tap("New test reminder")
	if !a.studyPlanner.editing {
		t.Fatal("no editor")
	}
	a.studyPlanner.title.SetText("Mock 1")
	a.studyPlanner.when.SetText("2026-08-11 08:30")
	frame()
	tap("Save")
	if len(a.cfg.TestReminders) != 1 || a.cfg.TestReminders[0].Title != "Mock 1" {
		t.Fatal(a.cfg.TestReminders)
	}
	tap("Edit")
	if got := a.studyPlanner.title.Text(); got != "Mock 1" {
		t.Fatal(got)
	}
	a.studyPlanner.title.SetText("Mock 2")
	tap("Save")
	if len(a.cfg.TestReminders) != 1 || a.cfg.TestReminders[0].Title != "Mock 2" {
		t.Fatal(a.cfg.TestReminders)
	}
	tap("Remove")
	if len(a.cfg.TestReminders) != 0 {
		t.Fatal(a.cfg.TestReminders)
	}
}
