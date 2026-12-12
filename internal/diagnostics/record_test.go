//go:build tabletdebug && (android || tabletpreview)

package diagnostics

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRecorderBoundsPrivacy(t *testing.T) {
	Clear()
	t.Cleanup(Clear)
	if Active() || Report() != nil {
		t.Fatal("must be off by default")
	}
	SetDevice("SM-TEST", "36", "", 120)
	Start()
	if left := time.Until(Deadline()); left <= 0 || left > Limit {
		t.Fatal("bad deadline")
	}
	t0 := time.Now()
	Event("secret.pdf", t0, true)
	Frame(t0, t0, t0, t0, t0, "secret.pdf", 0, 1, 1)
	for range maxFrames + 4 {
		Frame(t0.Add(-3*time.Millisecond), t0, t0.Add(200*time.Microsecond), t0.Add(time.Millisecond), t0.Add(3*time.Millisecond), "pdf", 3, 1600, 1200)
	}
	for range maxEvents + 7 {
		Event("pdf.render", t0, false)
	}
	Stop()
	report := string(Report())
	for _, s := range []string{"SM-TEST", "overwritten_frames=4", "overwritten_events=7", ",pdf,1000,2000,3,1600,1200,3000,200", "pdf.render"} {
		if !strings.Contains(report, s) {
			t.Error("missing", s)
		}
	}
	if len(report) > 1<<20 || strings.Contains(report, "secret") {
		t.Fatal("unbounded or unfiltered")
	}
	Start()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 500 {
				Event("pdf.open", time.Now(), true)
				Frame(t0, t0, t0, t0, t0, "home", 0, 1, 1)
			}
		})
	}
	Stop()
	wg.Wait()
	if r := string(Report()); strings.Contains(r, "pdf.render") {
		t.Fatal("old session retained")
	}
	Clear()
	if Active() || Report() != nil {
		t.Fatal("clear failed")
	}
}

func TestDetailedDiagnosticsWhitelistAndPacing(t *testing.T) {
	Clear()
	t.Cleanup(Clear)
	SetDevice("Example", "API 35", "", 120)
	StartDetailed(true)
	t0 := time.Now()
	Frame(t0, t0, t0, t0, t0, "settings", 1, 100, 100, "About")
	t1 := t0.Add(17 * time.Millisecond)
	Frame(t1, t1, t1, t1, t1, "settings", 1, 100, 100, "/private/name.pdf")
	Stop()
	for _, want := range []string{"About,0,", "screen_pacing screen=settings frames=2", "app_intervals_over_1_5x_mode=1", "not displayed frames or drop counts"} {
		if !strings.Contains(string(Report()), want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(string(Report()), "/private") {
		t.Fatal("arbitrary settings text leaked")
	}
}

func TestDiagnosticPausesAreRelativeAndBounded(t *testing.T) {
	start := time.Unix(1234567890, 0)
	end := start.Add(time.Second)
	ended := []time.Time{end.Add(time.Millisecond), start.Add(20 * time.Millisecond), start.Add(3 * time.Millisecond), start.Add(-time.Millisecond)}
	pauses := []time.Duration{10, 2 * time.Millisecond, time.Millisecond, 10}
	got := sessionPauses(start, end, ended, pauses)
	if len(got) != 2 || got[0] != (gcPause{3000, 1000}) || got[1] != (gcPause{20000, 2000}) {
		t.Fatal(got)
	}
}
