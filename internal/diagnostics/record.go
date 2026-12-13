//go:build tabletdebug && (android || tabletpreview)

// Package diagnostics holds a temporary, explicitly started tablet trace.
// Never store text, paths, errors, account identifiers or input coordinates.
package diagnostics

import (
	"bytes"
	"fmt"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxFrames = 8192
	maxEvents = 256
	Limit     = 2 * time.Minute
)

type device struct {
	model, android, gpu string
	hz                  float32
}
type frame struct {
	at, layout, submit  int64
	dispatch, callbacks int64
	screen, section     string
	gc, heap            int64
	flags               uint16
	width, height       int
}
type event struct {
	at, duration int64
	kind         string
	failed       bool
}
type gcPause struct{ end, total int64 }

type recording struct {
	start, end    time.Time
	timer         *time.Timer
	device        device
	frames        [maxFrames]frame
	events        [maxEvents]event
	nf, ne        int
	detailed      bool
	gcBase        uint64
	samples       [2]metrics.Sample
	pauses        []gcPause
	limit         time.Duration
	done          chan struct{}
	sample        func() (Resources, bool)
	sampleMu      sync.Mutex
	resources     [maxResources]resourcePoint
	nr            int
	resourcesOnly bool
	display       DisplayRecorder
	displayPhase  int
	displayReport string
}

var mu sync.Mutex
var active, frameActive atomic.Bool
var current *recording
var hardware device

func Active() bool { return active.Load() }

// Only platform build fields, never the user's configurable device name.
func SetDevice(model, android, gpu string, hz float32) {
	field := func(s string) string {
		if s == "" || len(s) > 64 {
			return "unknown"
		}
		for _, r := range s {
			if r < 32 || r > 126 {
				return "unknown"
			}
		}
		return s
	}
	if !(hz >= 1 && hz <= 500) {
		hz = 0
	}
	mu.Lock()
	hardware = device{field(model), field(android), field(gpu), hz}
	if Active() {
		current.device = hardware
	}
	mu.Unlock()
}

func Start() { StartDetailed(false) }

func StartDetailed(detailed bool) { startRecording(detailed, false) }
func StartResources()             { startRecording(false, true) }

func startRecording(detailed, resourcesOnly bool) {
	mu.Lock()
	defer mu.Unlock()
	if Active() {
		return
	}
	limit := Limit
	if resourcesOnly {
		limit = ResourceLimit
	}
	r := &recording{start: time.Now(), device: hardware, detailed: detailed, limit: limit, done: make(chan struct{}), sample: resourceSampler, resourcesOnly: resourcesOnly}
	if detailed {
		r.samples[0].Name = "/gc/cycles/total:gc-cycles"
		r.samples[1].Name = "/memory/classes/heap/objects:bytes"
		metrics.Read(r.samples[:])
		if v := r.samples[0].Value; v.Kind() == metrics.KindUint64 {
			r.gcBase = v.Uint64()
		}
	}
	current = r
	if !resourcesOnly && displayDriver != nil {
		r.display = displayDriver
		r.display.Start()
	}
	active.Store(true)
	frameActive.Store(!resourcesOnly)
	if r.sample != nil {
		go r.runResources()
	}
	r.timer = time.AfterFunc(limit, func() {
		mu.Lock()
		defer mu.Unlock()
		if current == r && Active() {
			stopLocked()
		}
	})
}
func stopLocked() {
	frameActive.Store(false)
	active.Store(false)
	close(current.done)
	current.end = time.Now()
	current.timer.Stop()
	if current.display != nil {
		current.displayReport = current.display.Stop()
	}
	if current.detailed {
		// Snapshot only when the opt-in session stops, never during a frame.
		var stats debug.GCStats
		debug.ReadGCStats(&stats)
		current.pauses = sessionPauses(current.start, current.end, stats.PauseEnd, stats.Pause)
	}
}
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if Active() {
		stopLocked()
	}
}
func Clear() {
	mu.Lock()
	defer mu.Unlock()
	if Active() {
		stopLocked()
	}
	current = nil
}
func Deadline() time.Time {
	mu.Lock()
	defer mu.Unlock()
	if !Active() {
		return time.Time{}
	}
	return current.start.Add(current.limit)
}

// Frame measures wall time in Go, not GPU time, present time or FPS.
func Frame(queued, start, callbacks, laid, done time.Time, screen string, flags uint16, width, height int, section ...string) {
	if !FramesActive() {
		return
	}
	switch screen {
	case "settings", "settings-overlay", "home", "templates", "notebook", "pdf", "loading", "saving", "menu":
	default:
		return
	}
	mu.Lock()
	defer mu.Unlock()
	r := current
	if !Active() || r.resourcesOnly || start.Before(r.start) {
		return
	}
	between := func(a, b time.Time) int64 {
		if a.IsZero() || b.IsZero() || b.Before(a) {
			return -1
		}
		return b.Sub(a).Microseconds()
	}
	if p := displayPhase(screen, flags); r.display != nil && r.displayPhase != p {
		r.displayPhase = p
		r.display.Phase(p)
	}
	sectionName := ""
	if len(section) > 0 && (screen == "settings" || screen == "settings-overlay") {
		switch section[0] {
		case "Appearance", "Home", "Library", "Notebooks", "Writing", "Writing & S Pen", "Reading", "Toolbar layout", "Notifications", "Your data", "Profile", "About":
			sectionName = section[0]
		}
	}
	gc, heap := int64(-1), int64(-1)
	if r.detailed {
		metrics.Read(r.samples[:])
		if v := r.samples[0].Value; v.Kind() == metrics.KindUint64 {
			gc = int64(v.Uint64() - r.gcBase)
		}
		if v := r.samples[1].Value; v.Kind() == metrics.KindUint64 {
			heap = int64(v.Uint64())
		}
	}
	r.frames[r.nf%maxFrames] = frame{
		at: start.Sub(r.start).Microseconds(), layout: laid.Sub(start).Microseconds(), submit: done.Sub(laid).Microseconds(),
		dispatch: between(queued, start), callbacks: between(start, callbacks),
		screen: screen, section: sectionName, flags: flags, width: width, height: height, gc: gc, heap: heap,
	}
	r.nf++
}

// Event accepts fixed categories only. A zero start marks an instantaneous event.
func Event(kind string, since time.Time, failed bool) {
	if !Active() {
		return
	}
	switch kind {
	case "pdf.open.missing", "pdf.open.denied", "pdf.open.empty", "pdf.open.password",
		"pdf.open.encryption", "pdf.open.format", "pdf.open.read", "pdf.open.other":
	case "pendock.module.nib", "pendock.module.width", "pendock.module.color", "pendock.module.presets":
	case "pendock.select.nib", "pendock.select.width", "pendock.select.color", "pendock.pin.color", "pendock.select.preset", "pendock.save.preset":
	case "pendock.move.left", "pendock.move.right", "pendock.move.top", "pendock.follow.left", "pendock.follow.right", "pendock.wheel.open", "pendock.wheel.close":
	case "pendock.sticky.add", "pendock.on", "pendock.off", "pendock.guide", "pendock.pen", "pendock.highlight", "pendock.erase", "pendock.undo", "pendock.redo", "pendock.collapse", "pendock.expand":
	case "pdf.open", "pdf.intent.begin", "pdf.intent.copy", "pdf.sizes", "pdf.render", "pdf.preview", "pdf.preview.visible", "home.save", "app.launch", "app.first-frame", "open", "save", "picker", "import", "export", "error", "mark":
	default:
		return
	}
	now := time.Now()
	mu.Lock()
	defer mu.Unlock()
	r := current
	if !Active() || now.Before(r.start) {
		return
	}
	var us int64
	if !since.IsZero() {
		if since.Before(r.start) {
			return
		}
		us = now.Sub(since).Microseconds()
	}
	r.events[r.ne%maxEvents] = event{now.Sub(r.start).Microseconds(), us, kind, failed}
	r.ne++
}

// A stopped session is immutable. Format it off the UI thread, without
// holding a lock. A new Start creates a separate recording.
func Report() []byte {
	mu.Lock()
	r := current
	ready := r != nil && !Active()
	mu.Unlock()
	if !ready {
		return nil
	}
	var b bytes.Buffer
	fmt.Fprintln(&b, "Dot for Tablet | opt-in diagnostics v6")
	fmt.Fprintf(&b, "model=%s android_api=%s gpu=%s refresh_hint_hz=%.1f arch=%s\n", r.device.model, r.device.android, r.device.gpu, r.device.hz, runtime.GOARCH)
	fmt.Fprintf(&b, "duration_ms=%d frames=%d overwritten_frames=%d events=%d overwritten_events=%d\n", r.end.Sub(r.start).Milliseconds(), r.nf, max(0, r.nf-maxFrames), r.ne, max(0, r.ne-maxEvents))
	fmt.Fprintln(&b, "Relative microseconds. Layout includes input and callbacks. Submit is Go Frame wall time, not GPU/display time. Gaps include idle. Dispatch is Gio frame event to Go loop; callbacks is the result-drain portion of layout. -1 means unavailable.")
	fmt.Fprintf(&b, "runtime_counters=%t; GC cycles are completed since recording start, not pause timing or proof of causation.\n", r.detailed)
	fmt.Fprintf(&b, "resources_only=%t\n", r.resourcesOnly)
	r.writeResources(&b)
	r.writePacing(&b)
	r.writeDisplay(&b)
	fmt.Fprintln(&b, "Flags: 1=viewport/list moved 2=ink 4=background art enabled 8=animations enabled 16=PenDock enabled 32=list fling or canvas animation active 64=list touch/scrollbar or canvas pan/pinch held 128=zoom scale changed 256=PenDock drawn 512=PenDock collapsed")
	fmt.Fprintln(&b, "start_us,screen,layout_us,submit_us,flags,width_px,height_px,dispatch_us,callbacks_us,settings_section,gc_cycles,heap_objects_bytes")
	for i := max(0, r.nf-maxFrames); i < r.nf; i++ {
		f := r.frames[i%maxFrames]
		fmt.Fprintf(&b, "%d,%s,%d,%d,%d,%d,%d,%d,%d,%s,%d,%d\n", f.at, f.screen, f.layout, f.submit, f.flags, f.width, f.height, f.dispatch, f.callbacks, f.section, f.gc, f.heap)
	}
	fmt.Fprintln(&b, "end_us,event,duration_us,failed")
	for i := max(0, r.ne-maxEvents); i < r.ne; i++ {
		e := r.events[i%maxEvents]
		fmt.Fprintf(&b, "%d,%s,%d,%t\n", e.at, e.kind, e.duration, e.failed)
	}
	if r.detailed {
		fmt.Fprintln(&b, "Go GC recent cycle totals; end is relative. Pause segments may not be contiguous.")
		fmt.Fprintln(&b, "gc_end_us,gc_total_pause_us")
		for _, sample := range r.pauses {
			fmt.Fprintf(&b, "%d,%d\n", sample.end, sample.total)
		}
	}
	return b.Bytes()
}

// Pacing summarizes app frame starts while the viewport was changing. A
// nominal refresh-mode interval is a reference, not a presentation trace.
func (r *recording) writePacing(b *bytes.Buffer) {
	type summary struct{ frames, moving, zoom, pairs, long, peak, slow int64 }
	var all summary
	byScreen := map[string]summary{}
	budget := 0.0
	if r.device.hz > 0 {
		budget = 1e6 / float64(r.device.hz)
	}
	var prev frame
	for i := max(0, r.nf-maxFrames); i < r.nf; i++ {
		f := r.frames[i%maxFrames]
		s := byScreen[f.screen]
		s.frames++
		if f.flags&128 != 0 {
			s.zoom++
		}
		if budget > 0 && float64(f.layout+f.submit) > budget {
			s.slow++
		}
		if f.flags&1 != 0 {
			s.moving++
			dt := f.at - prev.at
			if prev.flags&1 != 0 && prev.screen == f.screen && dt > 0 && dt <= 250000 {
				s.pairs++
				s.peak = max(s.peak, dt)
				if budget > 0 && float64(dt) > 1.5*budget {
					s.long++
				}
			}
		}
		byScreen[f.screen], prev = s, f
	}
	for _, screen := range [...]string{"home", "pdf", "notebook", "settings", "settings-overlay", "templates", "loading", "saving", "menu"} {
		s, ok := byScreen[screen]
		if !ok {
			continue
		}
		all.moving += s.moving
		all.pairs += s.pairs
		all.long += s.long
		all.peak = max(all.peak, s.peak)
		fmt.Fprintf(b, "screen_pacing screen=%s frames=%d moving=%d zoom=%d app_work_over_mode=%d motion_pairs=%d long_app_intervals=%d longest_pair_us=%d\n", screen, s.frames, s.moving, s.zoom, s.slow, s.pairs, s.long, s.peak)
	}
	fmt.Fprintf(b, "app_pacing moving=%d consecutive_motion_pairs=%d longest_pair_us=%d mode_budget_us=%.0f app_intervals_over_1_5x_mode=%d; not displayed frames or drop counts.\n", all.moving, all.pairs, all.peak, budget, all.long)
}

func sessionPauses(start, end time.Time, ended []time.Time, pauses []time.Duration) []gcPause {
	n := min(len(ended), len(pauses), 256)
	out := make([]gcPause, 0, n)
	// The runtime reports recent cycles most recent first.
	for i := n - 1; i >= 0; i-- {
		if ended[i].Before(start) || ended[i].After(end) || pauses[i] < 0 {
			continue
		}
		out = append(out, gcPause{ended[i].Sub(start).Microseconds(), pauses[i].Microseconds()})
	}
	return out
}
