// Package input turns pointer samples into ink widths.
//
// Gio's pointer.Event carries no pressure or tilt, so stroke width comes
// from one of two sources:
//   - a platform hook (Native) that reads the stylus straight from the OS
//     event stream (Android stylus pressure and tilt), or
//   - a pure-Go velocity model: fast strokes get thinner, like a real nib.
package input

import (
	"math"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
)

// Reading is one hardware stylus sample.
type Reading struct {
	Pressure     float32 // 0..1
	TiltX, TiltY float32 // -1..1
	// T is the OS event timestamp, on the same clock Gio uses for
	// pointer.Event.Time on that platform.
	T time.Duration
	// Merged are earlier pen samples the OS bundled into this event,
	// oldest first.
	Merged []Sample
	// Eraser: the pen's eraser end made it (Android).
	Eraser bool
}

// Sample is a pen sample the OS bundled into a later event.
type Sample struct {
	Off      f32.Point // px from that event's position
	Pressure float32   // 0..1
	T        time.Duration
}

// Native is a platform stylus hook.
type Native interface {
	// Attach is called with every app.ViewEvent so the hook can bind to
	// the native window.
	Attach(e app.ViewEvent)
	// At returns the stylus reading taken from the OS event with
	// timestamp t, i.e. the event that produced Gio's pointer.Event.
	At(t time.Duration) (Reading, bool)
	Name() string
}

// tolerance is how far apart a reading and a pointer event may be and
// still be matched. Gio stamps events with the OS event time, so matches
// are normally exact; the slack covers rounding.
const tolerance = 4 * time.Millisecond

// ring is a fixed-size buffer of recent readings, looked up by timestamp.
// Gio queues pointer events until the next frame, so "latest" would give
// every event in a frame the same pressure.
type ring struct {
	buf [256]Reading
	n   int
}

func (r *ring) add(rd Reading) { r.buf[r.n%len(r.buf)] = rd; r.n++ }

func (r *ring) at(t time.Duration) (Reading, bool) {
	best, bestD := Reading{}, tolerance+1
	for i := 0; i < min(r.n, len(r.buf)); i++ {
		d := r.buf[i].T - t
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = r.buf[i], d
		}
	}
	return best, bestD <= tolerance
}

// Provider is the InputProvider: for each pointer sample it reports a
// pressure in 0..1, real when a stylus is present, otherwise simulated
// from speed (slow = pressing harder, fast = lighter), so mouse and
// trackpad strokes still get natural thick/thin variation.
type Provider struct {
	native Native

	// PressureSeen is set once a real stylus reading has arrived.
	PressureSeen bool

	last  f32.Point
	lastT time.Duration
	sim   float32
}

func NewProvider() *Provider { return &Provider{native: newNative()} }

// NewProviderFor uses n as the stylus hook (tests stand in a pen with it).
func NewProviderFor(n Native) *Provider { return &Provider{native: n} }

func (p *Provider) Attach(e app.ViewEvent) { p.native.Attach(e) }

// Mode describes the active pressure source for the status bar.
func (p *Provider) Mode() string {
	if p.PressureSeen {
		return "Stylus pressure"
	}
	return "Simulated pressure"
}

// Begin starts a stroke at pos (pt).
func (p *Provider) Begin(pos f32.Point, t time.Duration) (pressure float32, real bool) {
	p.last, p.lastT, p.sim = pos, t, 0.55
	return p.Next(pos, t)
}

// Next returns the pressure for the next sample.
func (p *Provider) Next(pos f32.Point, t time.Duration) (pressure float32, real bool) {
	if r, ok := p.native.At(t); ok {
		p.PressureSeen = true
		p.last, p.lastT = pos, t
		return r.Pressure, true
	}
	dt := float32((t - p.lastT).Seconds())
	d := pos.Sub(p.last)
	p.last, p.lastT = pos, t
	if dt > 0 {
		speed := float32(math.Hypot(float64(d.X), float64(d.Y))) / dt // pt/s
		p.sim = clamp(0.8-speed/1400, 0.2, 0.8)
	}
	return p.sim, false
}

// Merged returns the pen samples the OS bundled into the pointer event at
// time t, oldest first.
func (p *Provider) Merged(t time.Duration) []Sample {
	if r, ok := p.native.At(t); ok {
		return r.Merged
	}
	return nil
}

// EraserAt reports whether the pen's eraser end made the event at time t.
func (p *Provider) EraserAt(t time.Duration) bool {
	r, ok := p.native.At(t)
	return ok && r.Eraser
}

func clamp(v, lo, hi float32) float32 { return max(lo, min(hi, v)) }
