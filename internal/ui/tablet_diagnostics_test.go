//go:build tabletpreview && tabletdebug

package ui

import (
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/diagnostics"
	"dot/internal/document"
)

func TestTabletDiagnostics(t *testing.T) {
	diagnostics.Clear()
	t.Cleanup(diagnostics.Clear)
	k := newKeyApp(t, document.New())
	a := k.App
	a.home, a.settingsUI.on = true, true
	a.results = make(chan func(), 4)
	a.path = "/private/data/secret-name.dott"
	size := image.Pt(1180, 3600)
	frame := func() {
		var ops op.Ops
		now := time.Now()
		gtx := layout.Context{Ops: &ops, Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size), Source: k.r.Source()}
		a.settingsClicks(gtx)
		a.settingsView(gtx)
		k.r.Frame(&ops)
		a.diagnosticFrame(now, now, now, time.Now(), size)
	}
	frame()
	if diagnostics.Active() || len(a.diagnosticRows(nil)) != 6 {
		t.Fatal("wrong initial state")
	}
	a.diagnostic.toggle.Click()
	frame()
	if !diagnostics.Active() {
		t.Fatal("start failed")
	}
	frame()
	a.notify("Couldn't save /private/data/secret.pdf")
	a.notify("Signed in as test@example.org")
	a.settingsUI.list.Position.Offset++
	now := time.Now()
	a.diagnosticFrame(now, now, now, now, size)
	a.diagnostic.toggle.Click()
	frame()
	select {
	case done := <-a.results:
		done()
	case <-time.After(2 * time.Second):
		t.Fatal("diagnostics stop didn't finish")
	}
	if diagnostics.Active() {
		t.Fatal("stop failed")
	}
	report := string(tabletDiagnosticReport())
	if strings.Contains(report, "private") || strings.Contains(report, "secret") || strings.Contains(report, "@") ||
		!strings.Contains(report, "app_version=") || !strings.Contains(report, ",settings,") || !strings.Contains(report, ",save,0,true") {
		t.Fatalf("bad report: %s", report)
	}
	a.diagnostic.clear.Click()
	frame()
	if tabletDiagnosticReport() != nil {
		t.Fatal("clear failed")
	}
	a.diagnostic.export.Click()
	frame()
	select {
	case done := <-a.results:
		done()
	case <-time.After(2 * time.Second):
		t.Fatal("empty export didn't finish")
	}
	if !strings.HasPrefix(a.toast, "Start Diagnostics") {
		t.Fatal(a.toast)
	}
}

func TestTabletDiagnosticChecklistKeepsUntestedSeparateFromFailed(t *testing.T) {
	var d diagnosticState
	d.markCheck(checkPassed)
	d.markCheck(checkFailed)
	d.markCheck(checkNotTested)
	if d.checkIndex != 3 {
		t.Fatalf("checklist did not advance: %d", d.checkIndex)
	}
	d.checkIndex = len(tabletChecks) - 1
	d.markCheck(checkPassed)
	if d.checkIndex != len(tabletChecks)-1 {
		t.Fatalf("cursor went beyond the last check: %d", d.checkIndex)
	}
	report := diagnosticChecklistReport(d.checkResults)
	for _, line := range []string{"launch=passed", "settings_scroll=failed", "pdf_import=not_tested", "resources=passed"} {
		if !strings.Contains(report, "\n"+line+"\n") {
			t.Errorf("missing result %q in %s", line, report)
		}
	}
}

func TestTabletDiagnosticsUsesActiveCanvas(t *testing.T) {
	diagnostics.Clear()
	t.Cleanup(diagnostics.Clear)
	a := newKeyApp(t, document.New()).App
	right := newKeyApp(t, document.New()).App
	right.cv.Doc.Pages[0].Background.Type = "pdf"
	a.pane, a.paneActive = right, true
	diagnostics.Start()
	sample := func() {
		now := time.Now()
		a.diagnosticFrame(now, now, now, now, image.Pt(1280, 800))
	}
	sample()
	right.settingsUI.over = true
	sample()
	right.settingsUI.over = false
	right.cv.Doc = nil
	sample()
	right.cv = nil
	sample()
	diagnostics.Stop()
	report := string(tabletDiagnosticReport())
	if !strings.Contains(report, ",pdf,") || !strings.Contains(report, ",settings-overlay,") || !strings.Contains(report, "frames=4 ") {
		t.Fatalf("wrong active view: %s", report)
	}
}

func TestTabletDiagnosticsLaunchArmedOnce(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	diagnostics.Clear()
	t.Cleanup(func() { diagnostics.Clear(); launchFirstFrame.Store(false) })
	beginTabletLaunchDiagnostics()
	if diagnostics.Active() {
		t.Fatal("unexpected recording")
	}
	p := diagnosticLaunchPath()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	beginTabletLaunchDiagnostics()
	if !diagnostics.Active() {
		t.Fatal("armed launch not recorded")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("launch switch wasn't consumed", err)
	}
	a := newKeyApp(t, document.New()).App
	now := time.Now()
	a.diagnosticFrame(now, now, now, now, image.Pt(1000, 1600))
	diagnostics.Stop()
	report := string(tabletDiagnosticReport())
	for _, want := range []string{"app.launch", "app.first-frame", "runtime_counters=true"} {
		if !strings.Contains(report, want) {
			t.Errorf("missing %s", want)
		}
	}
	beginTabletLaunchDiagnostics()
	if diagnostics.Active() {
		t.Fatal("one-shot arming triggered twice")
	}
}

func TestTabletDiagnosticsRecordsPenDockToggleAndDraw(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	diagnostics.Clear()
	t.Cleanup(diagnostics.Clear)
	a := newKeyApp(t, document.New()).App
	diagnostics.Start()
	var controls image.Point
	_, tapSetting := penDockTestFrames(image.Pt(420, 120), func(gtx C) {
		gtx.Constraints.Min = image.Point{}
		a.penDockSettingsClicks(gtx)
		controls = a.penDockControls(gtx).Size
	})
	tapSetting(controls.X-18, controls.Y/2)
	if !a.cfg.PenDock {
		t.Fatal("setting tap did not enable PenDock")
	}
	frame, tap := penDockTestFrames(image.Pt(800, 800), func(gtx C) {
		start := time.Now()
		a.diagnosticPenDockReset()
		drainBlocker(gtx)
		a.canvasArea(gtx)
		a.diagnosticFrame(start, start, start, time.Now(), gtx.Constraints.Max)
	})
	tap(38, 400-3*44+22+44*dockErase)
	tap(38, 400-3*44+22+44*dockHide)
	frame()
	tap(38, 400)
	a.home, a.settingsUI.on = true, true
	frame()
	tapSetting(controls.X-18, controls.Y/2)
	frame()
	diagnostics.Stop()
	report := string(tabletDiagnosticReport())
	for _, event := range []string{"on", "off", "erase", "collapse", "expand"} {
		if !strings.Contains(report, ",pendock."+event+",0,false") {
			t.Errorf("missing PenDock event %s", event)
		}
	}
	var visible, collapsed, hidden, off bool
	for _, row := range strings.Split(report, "\n") {
		cols := strings.Split(row, ",")
		if len(cols) != 12 {
			continue
		}
		flags, err := strconv.Atoi(cols[4])
		if err != nil {
			continue
		}
		visible = visible || cols[1] == "notebook" && flags&272 == 272
		collapsed = collapsed || cols[1] == "notebook" && flags&784 == 784
		hidden = hidden || cols[1] == "settings" && flags&272 == 16
		off = off || cols[1] == "settings" && flags&784 == 0
	}
	if !visible || !collapsed || !hidden || !off {
		t.Fatalf("expected visible, collapsed, enabled but hidden and disabled states; got %t %t %t %t\n%s", visible, collapsed, hidden, off, report)
	}
}

func TestTabletPenDockTouchDoesNotPanOrInkThroughRail(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	a.cfg.PenDock = true
	a.cv.Zoom = 2
	var ops op.Ops
	var router input.Router
	now := time.Now()
	size := image.Pt(800, 800)
	var previous canvas.DiagnosticViewport
	frame := func() (moved, ink, animation, held bool) {
		now = now.Add(16 * time.Millisecond)
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size), Source: router.Source()}
		drainBlocker(gtx)
		a.canvasArea(gtx)
		router.Frame(&ops)
		previous, moved, ink, animation, held, _ = a.cv.DiagnosticMotion(previous)
		return
	}
	frame()
	queue := func(kind pointer.Kind, source pointer.Source, x, y float32) {
		var buttons pointer.Buttons
		if source == pointer.Mouse && kind != pointer.Release {
			buttons = pointer.ButtonPrimary
		}
		router.Queue(pointer.Event{Kind: kind, Source: source, Position: f32.Pt(x, y), PointerID: 3, Buttons: buttons, Time: time.Duration(now.UnixNano())})
	}
	for _, source := range []pointer.Source{pointer.Touch, pointer.Mouse} {
		// Begin on the dock, drag outside, release over the underlying page.
		for _, e := range []struct {
			kind pointer.Kind
			x, y float32
		}{
			{pointer.Press, 38, 290}, {pointer.Move, 200, 180}, {pointer.Release, 200, 180},
		} {
			queue(e.kind, source, e.x, e.y)
			moved, ink, animation, held := frame()
			if moved || ink || animation || held || a.doc.Dirty {
				t.Fatalf("dock leaked %v %v to canvas", source, e.kind)
			}
		}
	}
	for i := range a.penDock.buttons {
		if _, found := a.moves[&a.penDock.buttons[i]]; found {
			t.Fatal("dock must not create idle button easing")
		}
	}
	queue(pointer.Press, pointer.Mouse, 200, 305)
	if _, ink, _, _ := frame(); !ink {
		t.Fatal("stylus no longer reaches the page outside the dock")
	}
	queue(pointer.Move, pointer.Mouse, 260, 320)
	frame()
	queue(pointer.Release, pointer.Mouse, 260, 320)
	frame()
	if !a.doc.Dirty {
		t.Fatal("stroke on page was not committed")
	}
}

// A stationary touch, a real drag and a released fling must not be
// indistinguishable when diagnosing long intervals between Settings frames.
func TestTabletDiagnosticsSettingsMotion(t *testing.T) {
	diagnostics.Clear()
	t.Cleanup(diagnostics.Clear)
	size := image.Pt(1800, 2880)
	a, r, frame := tabletSettingsFrame(t, size, true)
	diagnostics.Start()
	sample := func() {
		frame()
		now := time.Now()
		a.diagnosticFrame(now, now, now, now, size)
	}
	sample()
	for i, k := range []pointer.Kind{pointer.Press, pointer.Move, pointer.Move, pointer.Move, pointer.Release} {
		r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(400, 2100-float32(min(i, 3))*30), Time: time.Duration(i+1) * 11 * time.Millisecond})
		sample()
	}
	sample()
	diagnostics.Stop()
	var flags []int
	for _, line := range strings.Split(string(diagnostics.Report()), "\n") {
		fields := strings.Split(line, ",")
		if len(fields) >= 5 && fields[1] == "settings" {
			v, err := strconv.Atoi(fields[4])
			if err != nil {
				t.Fatal(err)
			}
			flags = append(flags, v&(1|32|64))
		}
	}
	if len(flags) != 7 || flags[0] != 0 || flags[1] != 64 || flags[2] != 65 || flags[6] != 33 {
		t.Fatalf("want idle, held, dragged, released fling states: %v", flags)
	}
}

func TestTabletResourceDiagnosticsStartsFromTouch(t *testing.T) {
	diagnostics.Clear()
	diagnostics.SetResourceSampler(func() (diagnostics.Resources, bool) {
		return diagnostics.Resources{Visible: 1, PSSKiB: 131072, CPUMs: 50, DevicePercent: 75, Plugged: 0}, true
	})
	t.Cleanup(func() { diagnostics.Clear(); diagnostics.SetResourceSampler(nil) })
	a := newKeyApp(t, document.New()).App
	a.results = make(chan func(), 4)
	var size image.Point
	_, tap := penDockTestFrames(image.Pt(420, 100), func(gtx C) {
		gtx.Constraints.Min = image.Point{}
		a.diagnosticClicks(gtx)
		size = a.diagnosticResources(gtx).Size
	})
	tap(size.X/2, size.Y/2)
	if !diagnostics.Active() || diagnostics.FramesActive() {
		t.Fatal("resource button did not start the lightweight mode")
	}
	diagnostics.StopWithResources()
	report := string(tabletDiagnosticReport())
	for _, want := range []string{"resources_only=true", "frames=0", "process_peak_sampled_pss_kib=131072", "entire device, not Dot"} {
		if !strings.Contains(report, want) {
			t.Errorf("missing %s", want)
		}
	}
}

type fakeAndroidWindowMetrics struct {
	starts, stops int
	phases        []int
}

func (m *fakeAndroidWindowMetrics) Start()      { m.starts++ }
func (m *fakeAndroidWindowMetrics) Phase(p int) { m.phases = append(m.phases, p) }
func (m *fakeAndroidWindowMetrics) Stop() string {
	m.stops++
	return "0\t0\t0\t0\t4\t0\t0\n6\t6\t2\t9100\t0\t60000\t120000\n0\t0\t0\t0\t0\t120000\t120000\n5\t0\t0\t7730\t0\t120000\t120000\n"
}

func TestTabletDiagnosticsWindowPhasesFromSettingsAndPDFTouch(t *testing.T) {
	diagnostics.Clear()
	m := &fakeAndroidWindowMetrics{}
	diagnostics.SetDisplayRecorder(m)
	t.Cleanup(func() { diagnostics.Clear(); diagnostics.SetDisplayRecorder(nil) })
	var size image.Point
	a := newKeyApp(t, document.New()).App
	a.results = make(chan func(), 4)
	_, tap := penDockTestFrames(image.Pt(420, 100), func(gtx C) {
		gtx.Constraints.Min = image.Point{}
		a.diagnosticClicks(gtx)
		size = a.diagnosticToggle(gtx).Size
	})
	if m.starts != 0 {
		t.Fatal("recorder installed without Start")
	}
	tap(size.X/2, size.Y/2)
	if !diagnostics.Active() || m.starts != 1 {
		t.Fatal("real Start control did not arm platform measurements")
	}

	screen := image.Pt(1800, 2880)
	settings, r, layoutSettings := tabletSettingsFrame(t, screen, true)
	sampleSettings := func() {
		layoutSettings()
		now := time.Now()
		settings.diagnosticFrame(now, now, now, now, screen)
	}
	sampleSettings()
	for i, k := range []pointer.Kind{pointer.Press, pointer.Move, pointer.Release} {
		r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, Position: f32.Pt(400, 2100-float32(i)*35), Time: time.Duration(i+1) * 20 * time.Millisecond})
		sampleSettings()
	}

	h := newPenDockSplitHarness(t, true)
	h.tapAt(image.Pt(300, 360))
	pdf := h.a
	pdf.cv.ZoomBy(2)
	h.frame()
	samplePDF := func() {
		now := time.Now()
		pdf.diagnosticFrame(now, now, now, now, h.size)
	}
	samplePDF()
	h.sendAt(pointer.Press, pointer.Touch, 1, image.Pt(230, 450))
	h.sendAt(pointer.Move, pointer.Touch, 1, image.Pt(240, 380))
	samplePDF()
	h.sendAt(pointer.Release, pointer.Touch, 1, image.Pt(240, 380))
	h.sendAt(pointer.Press, pointer.Touch, 1, image.Pt(170, 420))
	h.sendAt(pointer.Press, pointer.Touch, 2, image.Pt(300, 420))
	h.sendAt(pointer.Move, pointer.Touch, 1, image.Pt(140, 420))
	h.sendAt(pointer.Move, pointer.Touch, 2, image.Pt(350, 420))
	samplePDF()
	tap(size.X/2, size.Y/2)
	select {
	case done := <-a.results:
		done()
	case <-time.After(2 * time.Second):
		t.Fatal("timed out stopping recording")
	}
	if m.stops != 1 {
		t.Fatal("platform listener did not stop")
	}
	for _, p := range []int{1, 2, 3} {
		found := false
		for _, got := range m.phases {
			if got == p {
				found = true
			}
		}
		if !found {
			t.Errorf("missing platform phase %d in %v", p, m.phases)
		}
	}
	report := string(tabletDiagnosticReport())
	for _, want := range []string{"settings_scroll,6,6,2,9100,0,60000,120000", "pdf_scroll,0,0,0,0,0,120000,120000", "pdf_zoom,5,0,0,7730,0,120000,120000", "separate SurfaceView"} {
		if !strings.Contains(report, want) {
			t.Errorf("missing %s", want)
		}
	}
	diagnostics.StartResources()
	diagnostics.Stop()
	if m.starts != 1 || m.stops != 1 || strings.Contains(string(tabletDiagnosticReport()), "android_window_frame_metrics") {
		t.Fatal("resource-only recording enabled display metrics")
	}
}

func TestTabletDiagnosticPriorExitFiltersPrivateText(t *testing.T) {
	if got := previousExitSummary("native_crash"); got != "android_previous_exit_last_30_minutes=native_crash\n" {
		t.Fatalf("missing exit category: %q", got)
	}
	if got := previousExitSummary("file=private PDF; PID=55"); got != "" {
		t.Fatalf("diagnostic exported unrecognized text: %q", got)
	}
}
