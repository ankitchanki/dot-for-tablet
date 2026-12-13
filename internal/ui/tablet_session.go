package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"gioui.org/op"
)

// This is a single private summary, not an activity log. It contains no
// document names, content, paths, or other identifying fields.
type tabletSessionSummary struct {
	Start, End time.Time
	Seconds    int64
}

const tabletSessionCheckpoint = time.Minute

type tabletSession struct {
	enabled      bool
	previous     tabletSessionSummary // frozen when this process starts
	written      tabletSessionSummary
	wroteAt      time.Time
	start, end   time.Time
	active, next time.Time
	foreground   time.Duration
	writes       chan tabletSessionSummary
	done         chan struct{}
}

func newTabletSession(enabled bool) *tabletSession {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	return tabletSessionAt(filepath.Join(dir, "dot", "notebook-session.json"), enabled)
}

func tabletSessionAt(path string, enabled bool) *tabletSession {
	s := &tabletSession{enabled: enabled, writes: make(chan tabletSessionSummary, 1), done: make(chan struct{})}
	if enabled {
		s.previous = loadTabletSession(path)
	}
	go func() {
		defer close(s.done)
		if !enabled {
			os.Remove(path) // also discard an interrupted opt-out
		}
		for item := range s.writes {
			if item.valid() {
				saveTabletSession(path, item)
			} else {
				os.Remove(path)
			}
		}
	}()
	return s
}

func (r tabletSessionSummary) valid() bool {
	return !r.Start.IsZero() && r.End.After(r.Start) && r.Seconds >= 1 &&
		r.Seconds <= int64(r.End.Sub(r.Start)/time.Second)
}

func loadTabletSession(path string) tabletSessionSummary {
	f, err := os.Open(path)
	if err != nil {
		return tabletSessionSummary{}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 1025))
	var r tabletSessionSummary
	if err != nil || len(data) > 1024 || json.Unmarshal(data, &r) != nil || !r.valid() {
		return tabletSessionSummary{}
	}
	return r
}

func saveTabletSession(path string, r tabletSessionSummary) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".notebook-session-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}

// One producer (the window goroutine), one writer. A fresh snapshot can
// replace an unconsumed one; a running write completes before the next.
func (s *tabletSession) queue(r tabletSessionSummary) {
	select {
	case <-s.writes:
	default:
	}
	s.writes <- r
}

func (s *tabletSession) setEnabled(enabled bool) {
	if s == nil || enabled == s.enabled {
		return
	}
	s.enabled = enabled
	if !enabled {
		s.previous, s.written, s.wroteAt = tabletSessionSummary{}, tabletSessionSummary{}, time.Time{}
		s.start, s.active, s.end, s.next = time.Time{}, time.Time{}, time.Time{}, time.Time{}
		s.foreground = 0
		s.queue(tabletSessionSummary{})
	}
}

func tabletNotebookForeground(a *App, focused bool) bool {
	if !touchUI || a == nil || !focused {
		return false
	}
	if a.paneActive && a.pane != nil {
		a = a.pane
	}
	return a.doc != nil && !a.home && a.loading == "" &&
		!a.homeUI.saving && !a.settingsUI.over && !a.settingsUI.on
}

// observe advances only during the book's foreground intervals. A
// checkpoint does not end the interval and causes no notebook autosave.
func (s *tabletSession) observe(now time.Time, active bool) {
	if s == nil || !s.enabled {
		return
	}
	switch {
	case active && s.active.IsZero():
		if s.start.IsZero() {
			s.start = now
		}
		s.active, s.next = now, now.Add(tabletSessionCheckpoint)
	case !active && !s.active.IsZero():
		s.foreground += max(0, now.Sub(s.active))
		s.active, s.end, s.next = time.Time{}, now, time.Time{}
		s.checkpoint(now, false)
	case active && !now.Before(s.next):
		s.checkpoint(now, false)
		s.next = now.Add(tabletSessionCheckpoint)
	}
}

// Frequent notebook/Home switches share the same one-minute checkpoint
// budget. A real loss of foreground can seal the last partial interval.
func (s *tabletSession) checkpoint(now time.Time, force bool) {
	if !force && !s.wroteAt.IsZero() && now.Sub(s.wroteAt) < tabletSessionCheckpoint {
		return
	}
	end, elapsed := s.end, s.foreground
	if !s.active.IsZero() {
		end, elapsed = now, elapsed+max(0, now.Sub(s.active))
	}
	r := tabletSessionSummary{
		Start:   s.start.Truncate(time.Second),
		End:     end.Truncate(time.Second),
		Seconds: int64(elapsed / time.Second),
	}
	if r.valid() && r != s.written {
		s.written, s.wroteAt = r, now
		s.queue(r)
	}
}

func (s *tabletSession) frame(gtx C, a *App, focused bool) {
	if s == nil || !s.enabled {
		return
	}
	s.observe(time.Now(), tabletNotebookForeground(a, focused))
	if !s.next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: s.next}) // never keep the background window awake
	}
}

// Android pause can stop frames immediately, so seal the interval
// from the configuration or view-detach event itself, not the next frame.
func (s *tabletSession) stopForeground() {
	if s != nil && s.enabled {
		now := time.Now()
		s.observe(now, false)
		s.checkpoint(now, true)
	}
}

func (a *App) setTabletSessionSummary(enabled bool) {
	a.cfg.TabletSessionSummary = enabled
	if a.backupParent != nil {
		a.backupParent.cfg.TabletSessionSummary = enabled
	}
	if a.pane != nil {
		a.pane.cfg.TabletSessionSummary = enabled
	}
	a.tabletSession.setEnabled(enabled)
}

func (s *tabletSession) close() {
	if s == nil {
		return
	}
	s.stopForeground()
	close(s.writes)
	<-s.done // at window teardown only
}

func (r tabletSessionSummary) label(loc *time.Location) string {
	if !r.valid() {
		return ""
	}
	start, end := r.Start.In(loc), r.End.In(loc)
	endLayout := "15:04"
	if start.Year() != end.Year() || start.YearDay() != end.YearDay() {
		endLayout = "2 Jan 15:04"
	}
	length := fmt.Sprintf("%d min", r.Seconds/60)
	if r.Seconds < 60 {
		length = "<1 min"
	}
	return fmt.Sprintf("Previous session · %s–%s · %s in notebooks", start.Format("2 Jan 15:04"), end.Format(endLayout), length)
}
