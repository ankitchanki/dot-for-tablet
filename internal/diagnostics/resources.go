//go:build tabletdebug && (android || tabletpreview)

package diagnostics

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const ResourceLimit = 10 * time.Minute
const resourceInterval = 20 * time.Second
const maxResources = 40

// -1 is unavailable; this structure carries no identifiers or document data.
type Resources struct {
	Visible, PSSKiB, CPUMs, BackgroundMs, BackgroundCPUMs, Transitions int64
	DevicePercent, Plugged, DeviceChargeUAh                            int64
}

type resourcePoint struct {
	at int64
	Resources
}

var resourceSampler func() (Resources, bool)

// SetResourceSampler is registered by the Android preview; host tests do
// not fake hardware unless they install an explicit test sample.
func SetResourceSampler(f func() (Resources, bool)) {
	mu.Lock()
	resourceSampler = f
	mu.Unlock()
}

func ParseResources(s string) (Resources, bool) {
	var a [9]int64
	if len(s) > 250 {
		return Resources{}, false
	}
	fields := strings.Split(s, "\t")
	if len(fields) != len(a) {
		return Resources{}, false
	}
	for i, f := range fields {
		n, err := strconv.ParseInt(f, 10, 64)
		if err != nil || n < -1 {
			return Resources{}, false
		}
		a[i] = n
	}
	if a[0] > 1 || a[6] > 100 || a[7] > 1 {
		return Resources{}, false
	}
	return Resources{a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7], a[8]}, true
}

func (r *recording) runResources() {
	t := time.NewTicker(resourceInterval)
	defer t.Stop()
	for {
		r.captureResource()
		select {
		case <-r.done:
			return
		case <-t.C:
		}
	}
}

func (r *recording) captureResource() {
	if r.sample == nil || !Active() {
		return
	}
	r.sampleMu.Lock()
	defer r.sampleMu.Unlock()
	mu.Lock()
	valid := Active() && current == r && r.nr < maxResources
	mu.Unlock()
	if !valid {
		return
	}
	at := time.Now()
	row, ok := r.sample()
	if !ok {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if Active() && current == r && r.nr < maxResources {
		r.resources[r.nr] = resourcePoint{at.Sub(r.start).Milliseconds(), row}
		r.nr++
	}
}

// StopWithResources adds a final sample before sealing the active report.
// Call it from an I/O worker, not the UI thread.
func StopWithResources() {
	mu.Lock()
	r := current
	mu.Unlock()
	if r == nil {
		return
	}
	r.captureResource()
	mu.Lock()
	defer mu.Unlock()
	if current == r && Active() {
		stopLocked()
	}
}

func (r *recording) writeResources(b *bytes.Buffer) {
	fmt.Fprintln(b, "resources: PSS is app process RAM incl. shared-page proportion, excluding separate renderer processes. Activity onStart/onStop defines visibility. CPU is process CPU time, not power. Battery readings are for the entire device, not Dot. -1 means unavailable.")
	if r.nr == 0 {
		fmt.Fprintln(b, "resource_samples=0")
		return
	}
	first, last := r.resources[0], r.resources[r.nr-1]
	maxPSS := int64(-1)
	unplugged := true
	for i := range r.nr {
		maxPSS = max(maxPSS, r.resources[i].PSSKiB)
		unplugged = unplugged && r.resources[i].Plugged == 0
	}
	delta := func(first, last int64) int64 {
		if r.nr < 2 || first < 0 || last < first {
			return -1
		}
		return last - first
	}
	batteryDelta := "unavailable"
	if r.nr > 1 && unplugged && first.DeviceChargeUAh >= 0 && last.DeviceChargeUAh >= 0 {
		batteryDelta = fmt.Sprintf("%+d", last.DeviceChargeUAh-first.DeviceChargeUAh)
	}
	fmt.Fprintf(b, "resource_samples=%d span_ms=%d process_peak_sampled_pss_kib=%d process_cpu_delta_ms=%d activity_background_elapsed_ms=%d process_background_cpu_delta_ms=%d visibility_transitions=%d device_charge_delta_uah=%s\n",
		r.nr, last.at-first.at, maxPSS, delta(first.CPUMs, last.CPUMs), delta(first.BackgroundMs, last.BackgroundMs),
		delta(first.BackgroundCPUMs, last.BackgroundCPUMs), delta(first.Transitions, last.Transitions), batteryDelta)
	fmt.Fprintln(b, "resource_at_ms,activity_visible,process_pss_kib,process_cpu_total_ms,background_wall_total_ms,background_cpu_total_ms,visibility_changes_total,device_battery_percent,device_plugged,device_charge_uah")
	for i := range r.nr {
		x := r.resources[i]
		fmt.Fprintf(b, "%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", x.at, x.Visible, x.PSSKiB, x.CPUMs, x.BackgroundMs, x.BackgroundCPUMs,
			x.Transitions, x.DevicePercent, x.Plugged, x.DeviceChargeUAh)
	}
}

// Separate from frame capture so resource-only mode doesn't make the
// app measure every frame.
func FramesActive() bool { return frameActive.Load() }
