//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"io"
	"math"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	stylus "dot/internal/input"
	"dot/internal/settings"
)

func TestP10QAPublicFlowSettingsDockRecallResume(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	setUIScale(0)
	defer func() { accentName = ""; setUIScale(0); applyTheme(false, nil); motionOff = false }()
	pdfDoc := document.New()
	pdfDoc.Pages = append(pdfDoc.Pages, pdfDoc.Pages[0].Clone())
	for _, p := range pdfDoc.Pages {
		p.TopLayer().Items = append(p.TopLayer().Items, document.NewText(f32.Pt(90, 550), 22, document.Black, "Wetlands protect biodiversity."))
	}
	var pdf bytes.Buffer
	if err := export.PDF(&pdf, pdfDoc); err != nil {
		t.Fatal(err)
	}
	a := newSharedApp(t)
	a.cfg.TourDone, a.cfg.HomeTourDone, a.cfg.SearchIntroDone = true, true, true
	q := documentQueue{files: make(chan sharedDocument, 1)}
	q.offer(sharedDocument{io.NopCloser(bytes.NewReader(pdf.Bytes())), "Study.pdf", "application/pdf", false})
	drainIncoming(t, a, &q)
	path := a.path
	a.cv.Input = stylus.NewProviderFor(&fakeDockPen{hardware: true})
	var router input.Router
	var ops op.Ops
	now := time.Now()
	frame := func() {
		a.drainResults()
		now = now.Add(16 * time.Millisecond)
		ops.Reset()
		a.winTitle = a.baseName() + " — dot!"
		g := C{Now: now, Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1280, 1000))}
		a.layoutWindow(g)
		router.Frame(&ops)
	}
	wait := func(label string, ok func() bool) {
		t.Helper()
		due := time.Now().Add(7 * time.Second)
		for !ok() && time.Now().Before(due) {
			frame()
			time.Sleep(5 * time.Millisecond)
		}
		if !ok() {
			t.Fatalf("%s (toast %q)", label, a.toast)
		}
	}
	queue := func(kind pointer.Kind, src pointer.Source, at image.Point) {
		buttons := pointer.Buttons(0)
		if src == pointer.Mouse && kind != pointer.Release {
			buttons = pointer.ButtonPrimary
		}
		router.Queue(pointer.Event{Kind: kind, Source: src, PointerID: 45, Buttons: buttons, Time: time.Duration(now.UnixNano()), Position: f32.Pt(float32(at.X), float32(at.Y))})
		frame()
	}
	tap := func(at image.Point, src pointer.Source) {
		t.Helper()
		queue(pointer.Press, src, at)
		queue(pointer.Release, src, at)
		frame()
	}
	var bounds func([]input.SemanticNode, string) image.Rectangle
	bounds = func(nodes []input.SemanticNode, s string) image.Rectangle {
		for _, n := range nodes {
			if (n.Desc.Label == s || n.Desc.Description == s) && n.Desc.Gestures&input.ClickGesture != 0 {
				return n.Desc.Bounds
			}
			if r := bounds(n.Children, s); !r.Empty() {
				return r
			}
		}
		return image.Rectangle{}
	}
	see := func(s string) image.Rectangle { return bounds(router.AppendSemantics(nil), s) }
	tapLabel := func(s string) {
		t.Helper()
		r := see(s)
		if r.Empty() {
			t.Fatalf("missing %q (over=%v menu=%v pages=%v selection=%v)", s, a.settingsUI.over, a.showMenu, a.showPages, a.cv.HasSelection())
		}
		tap(r.Min.Add(r.Size().Div(2)), pointer.Touch)
	}
	frame()
	wait("import save", func() bool { return len(a.saving) == 0 })
	if filepath.Base(path) != "Study.dott" || a.doc.Pages[0].Background.Type != "pdf" {
		t.Fatal("not in imported PDF")
	}
	// Open the settings using its navigation action; the test drills each
	// following control via actual pointer taps inside the full App frame.
	a.openSettings()
	frame()
	tapLabel("About")
	tapLabel("Writing & stylus")
	tapLabel("PenDock")
	if !a.cfg.PenDock || !settings.Load().PenDock {
		t.Fatal("settings toggle did not persist")
	}
	tap(image.Pt(9, 130), pointer.Touch)
	if a.settingsUI.over {
		t.Fatal("did not return to reader")
	}
	rail := a.penDock.railRect
	if rail.Empty() || rail.Min.X != 0 {
		t.Fatalf("dock not flush in Reader: %v", rail)
	}
	hit := func(i int) { r := a.penDock.railRect; tap(image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+26+44*i), pointer.Touch) }
	hit(dockHighlight)
	if a.cv.Tool != canvas.Highlighter {
		t.Fatal("dock did not choose highlighter")
	}
	a.cv.HighlightSnap = false // selection of printed text unavailable in this synthetic draw
	prev := len(a.doc.Pages[0].TopLayer().Items)
	a.cv.CentreOn(a.doc.Pages[0], f32.Pt(280, 550))
	frame()
	start, end := image.Pt(560, 500), image.Pt(710, 500)
	queue(pointer.Press, pointer.Mouse, start)
	queue(pointer.Move, pointer.Mouse, start.Add(end.Sub(start).Div(2)))
	queue(pointer.Move, pointer.Mouse, end)
	queue(pointer.Release, pointer.Mouse, end)
	if items := a.doc.Pages[0].TopLayer().Items; len(items) != prev+1 || !document.IsHighlight(items[len(items)-1]) {
		t.Fatalf("on-canvas stylus did not write exactly one highlight: %v", items)
	}
	a.cv.SetTool(canvas.Select)
	tap(start.Add(end.Sub(start).Div(2)), pointer.Mouse)
	tapLabel("Make a revision card")
	a.recall.prompt.SetText("What protects biodiversity?")
	a.recall.answer.SetText("Wetlands.")
	tapLabel("Save card")
	if len(a.doc.RecallCards) != 1 {
		t.Fatal("card save")
	}
	wait("card write", func() bool { return len(a.saving) == 0 })
	a.cv.ZoomBy(1.35)
	for range 24 {
		frame()
	}
	a.cv.ScrollToPage(1)
	for range 60 {
		frame()
	}
	if a.cv.Current() != 1 {
		t.Fatal("failed to navigate to second page")
	}
	view, ok, moving := a.cv.PDFView()
	if !ok || moving {
		t.Fatal("view not settled")
	}
	a.goHome()
	wait("home", func() bool { return a.home && !a.homeUI.saving })
	wait("Continue reading", func() bool { return !see("Continue reading: Study").Empty() })
	tapLabel("Continue reading: Study")
	wait("resume", func() bool { return !a.home && a.loading == "" && a.path == path })
	frame()
	got, _, _ := a.cv.PDFView()
	if got.Zoom != view.Zoom || math.Abs(float64(got.Y-view.Y)) > .01 || a.cv.Current() != 1 {
		t.Fatalf("resume: %+v want %+v (Current=%d)", got, view, a.cv.Current())
	}
	a.showPages = true
	frame()
	tapLabel("Revision cards")
	if a.recall.revealed || a.recall.mode != recallReview {
		t.Fatal("cards did not open answer-hidden")
	}
	tapLabel("Reveal answer")
	if !a.recall.revealed {
		t.Fatal("answer tap did not reveal")
	}
	tapLabel("Go to source")
	if a.cv.Current() != 0 || a.cv.Zoom != view.Zoom || a.recall.mode != recallOff {
		t.Fatal("did not jump to source from different page at same zoom")
	}
}

func TestP10QAEverySettingsCategoryViaPointer(t *testing.T) {
	sections := []string{"Writing & stylus", "Reading", "Appearance", "Library", "Notebooks", "Your data", "Profile", "App & help", "About"}
	for _, tc := range []struct {
		name string
		home bool
	}{
		{"from-home", true}, {"from-reader", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, r, frame := tabletSettingsFrame(t, image.Pt(2400, 1440), tc.home)
			s := &a.settingsUI
			visible := append([]string(nil), sections...)
			if len(a.diagnosticRows(nil)) != 0 {
				visible = append(visible, "Diagnostics")
			}
			for i, label := range visible {
				b := settingsSemanticBounds(r, label)
				if b.Empty() {
					t.Fatalf("category %q missing from visual rail", label)
				}
				p := b.Min.Add(b.Size().Div(2))
				for j, k := range []pointer.Kind{pointer.Press, pointer.Release} {
					r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 43, Position: f32.Pt(float32(p.X), float32(p.Y)), Time: time.Duration(i*2+j+1) * 32 * time.Millisecond})
					frame()
				}
				frame()
				groups := 1
				if label == "Writing & stylus" {
					groups = 2 // S Pen controls and general writing controls.
				}
				if s.section != i || len(s.measure.groups) != groups {
					t.Fatalf("%q did not isolate its section: selected=%d groups=%v", label, s.section, s.measure.groups)
				}
			}
		})
	}
}
