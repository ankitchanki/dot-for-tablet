package idletrim

import (
	"sync"
	"testing"
	"time"
)

func TestTrimWaitsForQuietAndCoalesces(t *testing.T) {
	if Take(Quiet) {
		t.Fatal("unrequested trim")
	}
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(Request)
	}
	wg.Wait()
	for _, d := range []time.Duration{0, 2 * time.Second, Quiet - time.Nanosecond} {
		if Take(d) {
			t.Fatal("trim while drawing", d)
		}
	}
	if !Take(Quiet) || Take(Quiet) {
		t.Fatal("expected one trim after quiet period")
	}
	Request()
	if !Take(30 * time.Second) {
		t.Fatal("lost late cache eviction")
	}
}

func TestTabletIdleWatchOnlyWakesForActualTrimAndDefersActivity(t *testing.T) {
	q := queue{signal: make(chan struct{}, 1)}
	stop := make(chan struct{})
	done := make(chan struct{})
	probe := make(chan struct{}, 4)
	trimmed := make(chan struct{}, 4)
	allowQuiet := make(chan struct{})
	const quiet = 6 * time.Millisecond
	go func() {
		defer close(done)
		q.watch(stop, quiet, func() time.Duration {
			select {
			case probe <- struct{}{}:
			default:
			}
			select {
			case <-allowQuiet:
				return quiet
			default:
				return 0
			}
		}, func() { trimmed <- struct{}{} })
	}()
	defer func() { close(stop); <-done }()
	select {
	case <-probe:
		t.Fatal("idle watch polled without a request")
	case <-time.After(3 * quiet):
	}
	for range 12 {
		q.request()
	}
	select {
	case <-probe:
	case <-time.After(time.Second):
		t.Fatal("did not wake for a request")
	}
	select {
	case <-trimmed:
		t.Fatal("trimmed during input")
	case <-time.After(2 * quiet):
	}
	close(allowQuiet)
	select {
	case <-trimmed:
	case <-time.After(time.Second):
		t.Fatal("never trimmed once idle")
	}
	select {
	case <-trimmed:
		t.Fatal("duplicate trim despite coalesced requests")
	case <-time.After(3 * quiet):
	}
}
