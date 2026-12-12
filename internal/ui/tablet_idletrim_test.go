//go:build tabletpreview

package ui

import (
	"dot/internal/idletrim"
	"testing"
	"time"
)

func TestTabletHomeTrimAndWatcherShutdown(t *testing.T) {
	idletrim.Take(idletrim.Quiet)
	freeSoon()
	if idletrim.Take(2*time.Second) || !idletrim.Take(idletrim.Quiet) {
		t.Fatal("Home trim was not deferred until idle")
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { new(App).releaseMemoryWhenIdle(stop); close(done) }()
	close(stop)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("idle watcher retained a closed window")
	}
}
