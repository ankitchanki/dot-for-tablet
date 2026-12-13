//go:build tabletdebug && (android || tabletpreview)

package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"dot/internal/canvas"
	"dot/internal/diagnostics"
	"dot/internal/update"
)

type diagnosticState struct {
	toggle, export, clear, detailedToggle, launch, marker, resources widget.Clickable
	detailed, armed                                                  bool
	penDockDrawn, penDockCollapsed                                   bool
	section                                                          string
	sectionDistance                                                  int
	previous                                                         string
	first, offset                                                    int
	viewport                                                         canvas.DiagnosticViewport
	checkPrev, checkNext, checkPass, checkFail, checkSkip            widget.Clickable
	checkIndex                                                       int
	checkResults                                                     [len(tabletChecks)]checkResult
}

func init() {
	paletteSettings = append(paletteSettings, paletteSetting{"Diagnostics", "Diagnostics", "", "debug lag performance timing report"})
}

func (a *App) diagnosticRows(rows []setting) []setting {
	return append(rows,
		setting{"Diagnostics", "Local timings, device model and error categories. No note content. Stops after 2 minutes.", a.diagnosticToggle},
		setting{"RAM & battery check", "10-minute resource-only check. Shows app RAM and CPU, plus whole-device battery readings. Use Home to test background activity, then return and export.", a.diagnosticResources},
		setting{"Runtime counters", "Optional heap and GC counters. Choose this before starting.", a.diagnosticDetail},
		setting{"Record next launch", "Record once after a full restart within 30 minutes. No automatic upload.", a.diagnosticLaunch},
		setting{"Test checklist", "Mark each item as Passed, Failed or Not tested. Results are included in your exported report.", a.diagnosticChecklist},
		setting{"Diagnostic report", "Export stops recording. Starting again replaces the log. Nothing is uploaded automatically.", a.diagnosticActions})
}

type checkResult uint8

const (
	checkNotTested checkResult = iota
	checkPassed
	checkFailed
)

var tabletChecks = [...]struct{ id, label string }{
	{"launch", "Launch and open the Library"},
	{"settings_scroll", "Scroll Settings from top to bottom and back"},
	{"pdf_import", "Import a PDF and check its initial fit"},
	{"pdf_recents", "Reopen from Home and verify the last zoom"},
	{"pdf_scroll_zoom", "Scroll the PDF and pinch-zoom in and out"},
	{"stylus", "Write and erase with the S Pen; confirm fingers do not ink"},
	{"pendock", "Move PenDock across edges and try the tool wheel"},
	{"sticky_link", "Move a sticky note and test its hover or tap preview"},
	{"side_notes", "Switch PDF and note tabs, then verify autosave"},
	{"rich_import", "Open a styled HTML note and a Markdown file"},
	{"pdf_export", "Export an annotated page range, then reopen it"},
	{"export_cancel", "Cancel a PDF export and check there is no late save"},
	{"rename", "Rename a scratch notebook and try a conflicting name"},
	{"clean_ink", "Clean selected ink and undo to restore it"},
	{"resources", "Run the RAM & battery check and return from background"},
}

func (d *diagnosticState) markCheck(result checkResult) {
	d.checkResults[d.checkIndex] = result
	d.checkIndex = min(d.checkIndex+1, len(tabletChecks)-1)
}

func (a *App) diagnosticChecklist(gtx C) D {
	d := &a.diagnostic
	labels := [...]string{"Not tested", "Passed", "Failed"}
	title := fmt.Sprintf("%d/%d · %s (%s)", d.checkIndex+1, len(tabletChecks),
		tabletChecks[d.checkIndex].label, labels[d.checkResults[d.checkIndex]])
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return a.text(gtx, title, cText, 13) }),
		layout.Rigid(func(gtx C) D {
			return flowGap(gtx, 6,
				func(g C) D { return a.flatButton(g, &d.checkPrev, gInfo, "Previous", false) },
				func(g C) D { return a.flatButton(g, &d.checkNext, gInfo, "Next", false) },
				func(g C) D {
					return a.flatButton(g, &d.checkPass, gInfo, "Passed", d.checkResults[d.checkIndex] == checkPassed)
				},
				func(g C) D {
					return a.flatButton(g, &d.checkFail, gInfo, "Failed", d.checkResults[d.checkIndex] == checkFailed)
				},
				func(g C) D { return a.flatButton(g, &d.checkSkip, gInfo, "Not tested", false) })
		}))
}

func diagnosticChecklistReport(results [len(tabletChecks)]checkResult) string {
	labels := [...]string{"not_tested", "passed", "failed"}
	var b strings.Builder
	b.WriteString("\ntester_checklist: manual observations, not automatic measurements\n")
	for i, c := range tabletChecks {
		fmt.Fprintf(&b, "%s=%s\n", c.id, labels[results[i]])
	}
	return b.String()
}

func (a *App) diagnosticToggle(gtx C) D {
	label := "Start"
	running := diagnostics.Active()
	if running {
		label = "Stop"
		if deadline := diagnostics.Deadline(); !deadline.IsZero() {
			gtx.Execute(op.InvalidateCmd{At: deadline.Add(time.Millisecond * 50)})
		}
	}
	w := min(gtx.Dp(96), gtx.Constraints.Max.X)
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	return layout.Center.Layout(gtx, func(gtx C) D { return a.flatButton(gtx, &a.diagnostic.toggle, gInfo, label, running) })
}
func (a *App) diagnosticResources(gtx C) D {
	if diagnostics.Active() {
		gtx = gtx.Disabled()
	}
	return a.flatButton(gtx, &a.diagnostic.resources, gInfo, "Start check", false)
}

func (a *App) diagnosticDetail(gtx C) D {
	label := "Off"
	if a.diagnostic.detailed {
		label = "On"
	}
	return a.flatButton(gtx, &a.diagnostic.detailedToggle, gInfo, label, a.diagnostic.detailed)
}

func (a *App) diagnosticLaunch(gtx C) D {
	label := "Arm once"
	if a.diagnostic.armed {
		label = "Cancel"
	}
	return a.flatButton(gtx, &a.diagnostic.launch, gInfo, label, a.diagnostic.armed)
}

var launchFirstFrame atomic.Bool

func diagnosticLaunchPath() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "dot", "diagnostic-next-launch")
}

func beginTabletLaunchDiagnostics() {
	p := diagnosticLaunchPath()
	if p == "" {
		return
	}
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 1 {
		return
	}
	armed, readErr := os.ReadFile(p)
	if err := os.Remove(p); err != nil {
		return
	} // one shot; never re-arm itself
	age := time.Since(info.ModTime())
	if readErr != nil || len(armed) != 1 || (armed[0] != '0' && armed[0] != '1') || age < 0 || age > 30*time.Minute {
		return
	}
	diagnostics.StartDetailed(armed[0] == '1')
	diagnostics.Event("app.launch", time.Time{}, false)
	launchFirstFrame.Store(true)
}

func (a *App) diagnosticActions(gtx C) D {
	return flowGap(gtx, 8,
		func(gtx C) D { return a.flatButton(gtx, &a.diagnostic.export, gExport, "Export", false) },
		func(gtx C) D { return a.flatButton(gtx, &a.diagnostic.clear, gClose, "Clear", false) },
		func(gtx C) D { return a.flatButton(gtx, &a.diagnostic.marker, gInfo, "Mark", false) })
}

func (a *App) diagnosticClicks(gtx C) {
	d := &a.diagnostic
	if d.checkPrev.Clicked(gtx) {
		d.checkIndex = max(0, d.checkIndex-1)
	}
	if d.checkNext.Clicked(gtx) {
		d.checkIndex = min(d.checkIndex+1, len(tabletChecks)-1)
	}
	if d.checkPass.Clicked(gtx) {
		d.markCheck(checkPassed)
	}
	if d.checkFail.Clicked(gtx) {
		d.markCheck(checkFailed)
	}
	if d.checkSkip.Clicked(gtx) {
		d.markCheck(checkNotTested)
	}
	if d.detailedToggle.Clicked(gtx) {
		if diagnostics.Active() {
			a.notify("Stop recording before changing runtime counters.")
		} else {
			d.detailed = !d.detailed
		}
	}
	if d.resources.Clicked(gtx) {
		if diagnostics.Active() {
			a.notify("Stop the current diagnostics first.")
		} else {
			diagnostics.StartResources()
			a.notify("RAM and battery check started. Return here to stop or export.")
		}
	}

	if d.launch.Clicked(gtx) {
		p := diagnosticLaunchPath()
		if p == "" {
			a.notify("Couldn't prepare next-launch recording.")
		} else if d.armed {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				a.notify("Couldn't cancel launch recording.")
			} else {
				d.armed = false
				a.notify("Next-launch recording cancelled.")
			}
		} else {
			b := byte('0')
			if d.detailed {
				b = '1'
			}
			if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil || os.WriteFile(p, []byte{b}, 0600) != nil {
				a.notify("Couldn't prepare next-launch recording.")
			} else {
				d.armed = true
				a.notify("Armed once · fully close and relaunch Dot within 30 minutes.")
			}
		}
	}
	if d.marker.Clicked(gtx) {
		if diagnostics.Active() {
			diagnostics.Event("mark", time.Time{}, false)
			a.notify("Marked this point in the report.")
		} else {
			a.notify("Start recording before adding a mark.")
		}
	}
	if d.toggle.Clicked(gtx) {
		if diagnostics.Active() {
			a.async(func() func() {
				diagnostics.StopWithResources()
				return func() { a.notify("Diagnostics stopped. Export to save a report.") }
			})
		} else {
			d.previous = ""
			d.viewport = canvas.DiagnosticViewport{}
			diagnostics.StartDetailed(d.detailed)
			a.notify("Diagnostics recording for up to 2 minutes. Reproduce the issue now.")
		}
	}
	if d.clear.Clicked(gtx) {
		diagnostics.Clear()
		d.checkIndex, d.checkResults = 0, [len(tabletChecks)]checkResult{}
		a.notify("Cleared the in-memory diagnostic log")
	}
	if d.export.Clicked(gtx) {
		results := d.checkResults
		a.async(func() func() {
			diagnostics.StopWithResources()
			data := tabletDiagnosticReport()
			exit := tabletPreviousExit()
			if len(data) == 0 && (exit != "" || results != ([len(tabletChecks)]checkResult{})) {
				data = []byte("app_version=" + update.Version + " (tabletdebug; checklist only)\n")
			}
			if len(data) != 0 {
				data = append(data, previousExitSummary(exit)...)
				data = append(data, diagnosticChecklistReport(results)...)
			}
			return func() {
				if len(data) == 0 {
					a.notify("Start Diagnostics and reproduce the problem first.")
					return
				}
				a.exportBytes("Dot-diagnostics.txt", data, "Saved diagnostic report")
			}
		})
	}
}
func tabletDiagnosticReport() []byte {
	b := diagnostics.Report()
	if len(b) == 0 {
		return nil
	}
	return append([]byte("app_version="+update.Version+" (tabletdebug)\n"), b...)
}

// Keep the export categorical. Free-form Android process text is not data
// we collect or transmit, even if a platform build returns it.
func previousExitSummary(exit string) string {
	switch exit {
	case "not_responding", "java_crash", "native_crash", "low_memory", "user_requested", "signal", "other":
		return "android_previous_exit_last_30_minutes=" + exit + "\n"
	default:
		return ""
	}
}

// No raw messages enter the recorder: some errors contain names and paths.
func diagnosticNotice(msg string) {
	if !diagnostics.Active() {
		return
	}
	kind := ""
	for _, entry := range [...]struct{ prefix, key string }{
		{"Couldn't open the file picker", "picker"}, {"Couldn't open", "open"}, {"Couldn't read", "open"},
		{"Couldn't import", "import"}, {"Couldn't save", "save"}, {"Save failed", "save"},
		{"Export failed", "export"}, {"Couldn't", "error"},
	} {
		if strings.HasPrefix(msg, entry.prefix) {
			kind = entry.key
			break
		}
	}
	if kind != "" {
		diagnostics.Event(kind, time.Time{}, true)
	}
}

func diagnosticFrameMark() time.Time {
	if diagnostics.FramesActive() {
		return time.Now()
	}
	return time.Time{}
}

func diagnosticHomeSave(start time.Time, failed bool) {
	if !start.IsZero() {
		diagnostics.Event("home.save", start, failed)
	}
}

// Record only a coarse fixed group, not the displayed values or text.
func (a *App) diagnosticSettingsReset() {
	a.diagnostic.section, a.diagnostic.sectionDistance = "", int(^uint(0)>>1)
}

func (a *App) diagnosticSettingsGroup(name string, top, height int) {
	if !diagnostics.Active() {
		return
	}
	s := &a.settingsUI
	offset := s.list.Position.Offset
	if a.home && s.list.Position.First == 0 {
		offset = 0
	}
	if top+height <= offset {
		return
	}
	dist := max(0, top-offset)
	if dist < a.diagnostic.sectionDistance {
		a.diagnostic.section, a.diagnostic.sectionDistance = name, dist
	}
}

func diagnosticPenDockEvent(kind string, failed bool) {
	diagnostics.Event(kind, time.Time{}, failed)
}

func (a *App) diagnosticPenDockReset() {
	a.diagnostic.penDockDrawn, a.diagnostic.penDockCollapsed = false, false
	if a.pane != nil {
		a.pane.diagnostic.penDockDrawn, a.pane.diagnostic.penDockCollapsed = false, false
	}
}

func (a *App) diagnosticPenDockDraw(collapsed bool) {
	a.diagnostic.penDockDrawn, a.diagnostic.penDockCollapsed = true, collapsed
}

func (a *App) diagnosticFrame(queued, start, callbacks, laid time.Time, size image.Point) {
	if !diagnostics.FramesActive() {
		return
	}
	done := time.Now()
	if launchFirstFrame.Swap(false) {
		diagnostics.Event("app.first-frame", time.Time{}, false)
	}
	// Keep the label on the pane the user is interacting with. Timings
	// still cover the whole window, including the other side.
	if a.promote != nil {
		a = a.promote
	}
	if a.paneActive && a.pane != nil {
		a = a.pane
	}
	d := &a.diagnostic
	screen := "notebook"
	var pos layout.Position
	var viewport canvas.DiagnosticViewport
	var moving, inking, animating, held, zoomed bool
	switch {
	case a.homeUI.saving:
		screen = "saving"
	case a.home && a.settingsUI.on:
		screen, pos = "settings", a.settingsUI.list.Position
	case !a.home && a.settingsUI.over:
		screen, pos = "settings-overlay", a.settingsUI.list.Position
	case a.loading != "":
		screen = "loading"
	case a.home:
		screen, pos = a.homePage(), a.homeUI.list.Position
		if screen == "notebooks" {
			screen = "home"
		}
	case a.showMenu:
		screen = "menu"
	case a.cv != nil:
		// Current is clamped against the canvas document, not App.doc.
		if doc := a.cv.Doc; doc != nil && len(doc.Pages) > 0 {
			if page := doc.Pages[a.cv.Current()]; page != nil && page.Background.Type == "pdf" {
				screen = "pdf"
			}
		}
		viewport, moving, inking, animating, held, zoomed = a.cv.DiagnosticMotion(d.viewport)
		moving, zoomed = moving && d.previous == screen, zoomed && d.previous == screen
	}
	// A list can be held motionless, or still coasting after release.
	// Don't infer either state from integer offset changes alone.
	switch screen {
	case "settings", "settings-overlay":
		l := &a.settingsUI.list
		held = l.List.Dragging() || l.Scrollbar.Dragging()
		animating = l.List.Flinging()
	case "home", "templates":
		l := &a.homeUI.list
		held = l.List.Dragging() || l.Scrollbar.Dragging()
		animating = l.List.Flinging()
	}
	moving = moving || d.previous == screen && (d.first != pos.First || d.offset != pos.Offset)
	d.previous, d.first, d.offset, d.viewport = screen, pos.First, pos.Offset, viewport
	var flags uint16
	if moving {
		flags |= 1
	}
	if inking {
		flags |= 2
	}
	if !a.cfg.NoPenArt {
		flags |= 4
	}
	if !motionOff {
		flags |= 8
	}
	if a.cfg.PenDock {
		flags |= 16
	}
	if animating {
		flags |= 32
	}
	if held {
		flags |= 64
	}
	if zoomed {
		flags |= 128
	}
	if d.penDockDrawn {
		flags |= 256
		if d.penDockCollapsed {
			flags |= 512
		}
	}
	diagnostics.Frame(queued, start, callbacks, laid, done, screen, flags, size.X, size.Y, d.section)
}
