//go:build tabletdebug && (android || tabletpreview)

package diagnostics

import (
	"strings"
	"testing"
	"time"
)

func TestResourceSamplesSeparateProcessAndDevice(t *testing.T) {
	start, ok := ParseResources("1\t126976\t200\t60\t12\t0\t84\t0\t4201000")
	if !ok || start.PSSKiB != 126976 {
		t.Fatal(start)
	}
	finish, ok := ParseResources("1\t128000\t580\t1800\t32\t2\t84\t0\t4200800")
	if !ok {
		t.Fatal("end sample rejected")
	}
	r := recording{
		start: time.Now(), end: time.Now(), nr: 2, resourcesOnly: true,
		resources: [maxResources]resourcePoint{{0, start}, {3100, finish}},
	}
	current = &r
	t.Cleanup(func() { Clear() })
	got := string(Report())
	for _, val := range []string{"process_peak_sampled_pss_kib=128000", "process_cpu_delta_ms=380", "activity_background_elapsed_ms=1740", "process_background_cpu_delta_ms=20", "visibility_transitions=2", "device_charge_delta_uah=-200", "entire device, not Dot"} {
		if !strings.Contains(got, val) {
			t.Errorf("missing %s", val)
		}
	}
	r.resources[1].Plugged = 1
	if !strings.Contains(string(Report()), "device_charge_delta_uah=unavailable") {
		t.Fatal("charge delta shown across a plugged sample")
	}
}

func TestResourceOnlyDoesNotRecordFramesAndStops(t *testing.T) {
	Clear()
	SetResourceSampler(func() (Resources, bool) { return Resources{Visible: 1, PSSKiB: 65536}, true })
	t.Cleanup(func() { Clear(); SetResourceSampler(nil) })
	StartResources()
	if !Active() || FramesActive() || time.Until(Deadline()) < 9*time.Minute {
		t.Fatal("not resource-only")
	}
	now := time.Now()
	Frame(now, now, now, now, now, "home", 0, 600, 900)
	StopWithResources()
	got := string(Report())
	if Active() || !strings.Contains(got, "process_peak_sampled_pss_kib=65536") || !strings.Contains(got, " frames=0 ") {
		t.Fatalf("resource trace invalid: %s", got)
	}
}

func TestResourceParserRejectsUnknownFormatAndKeepsUnsupported(t *testing.T) {
	for _, s := range []string{"phone\tStreet name", "1\t-2\t4\t5\t6\t7\t8\t0\t9", "1\t2\t4\t5\t6\t7\t101\t0\t9"} {
		if _, ok := ParseResources(s); ok {
			t.Errorf("accepted %q", s)
		}
	}
	got, ok := ParseResources("-1\t-1\t200\t-1\t-1\t-1\t-1\t-1\t-1")
	if !ok || got.DeviceChargeUAh != -1 {
		t.Fatal("unsupported charge must not be zero")
	}
}
