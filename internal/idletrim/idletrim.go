// Package idletrim coalesces non-urgent tablet memory trims. App and PDF
// caches still evict immediately. Normal Go GC and Android's low-memory
// callback are deliberately independent of this flag.
package idletrim

import (
	"sync/atomic"
	"time"
)

const Quiet = 8 * time.Second

type queue struct {
	pending atomic.Bool
	signal  chan struct{}
}

var global = queue{signal: make(chan struct{}, 1)}

// Request marks the next idle period for a trim. A late background job
// can request another one even if the window is already idle.
func Request() { global.request() }

// Take claims pending work only when the tablet has stopped drawing.
func Take(idle time.Duration) bool { return global.take(idle, Quiet) }

func (q *queue) request() {
	q.pending.Store(true)
	select {
	case q.signal <- struct{}{}:
	default:
	}
}

func (q *queue) take(idle, quiet time.Duration) bool {
	return idle >= quiet && q.pending.Swap(false)
}

// Watch sleeps indefinitely until a cache actually releases memory. Only
// a pending trim needs a timer; never poll a quiet tablet just in case.
func Watch(stop <-chan struct{}, idle func() time.Duration, trim func()) {
	global.watch(stop, Quiet, idle, trim)
}

func (q *queue) watch(stop <-chan struct{}, quiet time.Duration, idle func() time.Duration, trim func()) {
	for {
		select {
		case <-stop:
			return
		case <-q.signal:
		}
		for q.pending.Load() {
			elapsed := idle()
			if elapsed >= quiet {
				select {
				case <-stop:
					return
				default:
				}
				if q.take(elapsed, quiet) {
					trim()
				}
				break
			}
			timer := time.NewTimer(quiet - elapsed)
			select {
			case <-stop:
				timer.Stop()
				return
			case <-timer.C:
				// If the user scrolled during the wait, delay again.
			}
		}
	}
}
