//go:build tabletpreview

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dot/internal/document"
)

func TestTabletSessionExcludesBackgroundAndKeepsOnlyPrevious(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	start := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	s := tabletSessionAt(path, true)
	s.observe(start, true)
	s.observe(start.Add(70*time.Second), true) // periodic crash checkpoint
	s.observe(start.Add(125*time.Second), false)
	second := start.Add(42 * time.Minute)
	s.observe(second, true)
	s.observe(second.Add(95*time.Second), false)
	if s.previous.valid() {
		t.Fatal("current process replaced its own previous-session card")
	}
	s.close()

	got := loadTabletSession(path)
	if !got.Start.Equal(start) || !got.End.Equal(second.Add(95*time.Second)) || got.Seconds != 220 {
		t.Fatalf("wrong local foreground summary: %+v", got)
	}
	b, err := os.ReadFile(path)
	mode, merr := os.Stat(path)
	if err != nil || merr != nil || mode.Mode().Perm() != 0600 || strings.Contains(string(b), "path") {
		t.Fatalf("session summary file is not private metadata: err %v %v", err, merr)
	}
	next := tabletSessionAt(path, true)
	if next.previous != got {
		t.Fatalf("did not load previous session: %+v", next.previous)
	}
	if l := next.previous.label(time.UTC); !strings.Contains(l, "12 Dec 15:00–15:43") || !strings.Contains(l, "3 min in notebooks") {
		t.Fatalf("unhelpful summary: %s", l)
	}
	next.setEnabled(false)
	next.observe(second.Add(3*time.Hour), true)
	next.close()
	if next.previous.valid() {
		t.Fatal("opt-out left the previous summary visible")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opt-out did not erase the stored summary", err)
	}
}

func TestTabletSessionCheckpointsDuringForeground(t *testing.T) {
	path := filepath.Join(t.TempDir(), "previous.json")
	start := time.Date(2026, 12, 12, 23, 59, 30, 0, time.UTC)
	s := tabletSessionAt(path, true)
	s.observe(start, true)
	s.observe(start.Add(time.Second*59), true)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a file was written before the checkpoint or pause", err)
	}
	s.observe(start.Add(time.Minute), true)
	// Close just the worker channel: mimic a process that didn't get a
	// second lifecycle event, with the latest checkpoint already queued.
	close(s.writes)
	<-s.done
	r := loadTabletSession(path)
	if r.Seconds != 60 || !r.End.Equal(start.Add(time.Minute)) ||
		!strings.Contains(r.label(time.UTC), "13 Dec 00:00") {
		t.Fatalf("bad restart checkpoint: %+v, %s", r, r.label(time.UTC))
	}
}

func TestTabletNotebookForegroundTracksOnlyActivePaneAndNoHome(t *testing.T) {
	a, other := &App{doc: document.New()}, &App{doc: document.New(), home: true}
	for _, tc := range []struct {
		name          string
		arrange       func()
		focused, want bool
	}{
		{"notebook", func() {}, true, true},
		{"background", func() {}, false, false},
		{"settings", func() { a.settingsUI.over = true }, true, false},
		{"split home", func() { a.settingsUI.over = false; a.pane = other; a.paneActive = true }, true, false},
		{"split load", func() { other.home, other.loading = false, "waiting" }, true, false},
		{"split notebook", func() { other.loading = "" }, true, true},
	} {
		tc.arrange()
		if got := tabletNotebookForeground(a, tc.focused); got != tc.want {
			t.Errorf("%s: foreground = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestTabletLastNotebookSkipsStaleAndDirectories(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Current.dott")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	a.cfg.Recent = []string{filepath.Join(dir, "Old.dott"), dir, path}
	if got := a.lastNotebook(); got != path {
		t.Fatalf("last notebook = %s, want %s", got, path)
	}
}

func TestTabletSessionRapidNavigationDoesNotWriteEveryTransition(t *testing.T) {
	s := tabletSessionAt(filepath.Join(t.TempDir(), "previous.json"), true)
	defer s.close()
	base := time.Date(2026, 12, 12, 12, 00, 0, 0, time.UTC)
	s.observe(base, true)
	s.observe(base.Add(2*time.Second), false)
	first := s.wroteAt
	for i := 5; i < 50; i += 5 {
		s.observe(base.Add(time.Second*time.Duration(i)), true)
		s.observe(base.Add(time.Second*time.Duration(i+1)), false)
	}
	if first.IsZero() || s.wroteAt != first || s.written.Seconds != 2 {
		t.Fatalf("rapid navigation caused extra writes: %v, %+v", s.wroteAt, s.written)
	}
	s.checkpoint(base.Add(52*time.Second), true)
	if s.written.Seconds != 11 {
		t.Fatalf("foreground loss did not save latest time: %+v", s.written)
	}
}
