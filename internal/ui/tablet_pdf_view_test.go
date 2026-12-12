//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/marks"
	"dot/internal/settings"
)

func TestTabletPDFViewImportAndRecents(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newSharedApp(t)
	a.cv.Wake = nil
	defer func() { a.flushPDFViews() }()
	d := document.New()
	d.Pages = append(d.Pages, document.New().Pages[0])
	var pdf bytes.Buffer
	if err := export.PDF(&pdf, d); err != nil {
		t.Fatal(err)
	}
	q := documentQueue{files: make(chan sharedDocument, 1)}
	wait := func() {
		for a.loading != "" || len(a.saving) > 0 || a.home && a.homeUI.sig == 0 {
			select {
			case fn := <-a.results:
				if fn != nil {
					fn()
				}
			case <-time.After(10 * time.Second):
				t.Fatal("open still pending")
			}
		}
	}
	open := func(name string) {
		t.Helper()
		q.offer(sharedDocument{io.NopCloser(bytes.NewReader(pdf.Bytes())), name, "application/pdf", false})
		drainIncoming(t, a, &q)
		wait()
		if a.home || a.doc.Pages[0].Background.Type != "pdf" {
			t.Fatalf("open failed: %q", a.toast)
		}
	}
	frame, _ := penDockTestFrames(image.Pt(1280, 800), func(gtx C) {
		drainBlocker(gtx)
		a.handleClicks(gtx)
		if !a.home {
			a.canvasArea(scaled(gtx, float32(uiScale)/100))
		}
	})
	recent := func(path string) {
		t.Helper()
		i := slices.Index(a.cfg.Recent, path)
		if i < 0 {
			t.Fatal("missing recent")
		}
		a.recent[i].Click()
		frame()
		wait()
		frame()
		if a.path != path || a.home {
			t.Fatalf("recent did not open %s: %s", path, a.toast)
		}
	}
	open("Study.pdf")
	frame()
	first := a.path
	before, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	fit := a.cv.Zoom
	if want := (800 - 2*64*float32(uiScale)/100) / a.doc.Pages[0].Height; math.Abs(float64(fit-want)) > .0001 {
		t.Fatalf("bad first fit: %.6f want %.6f", fit, want)
	}
	if err := marks.AddTags(first, "exam"); err != nil {
		t.Fatal(err)
	}
	a.zoomIn.Click()
	frame()
	if a.reading.done != nil || marks.Of(first).View != (marks.PDFView{}) {
		t.Fatal("wrote transient zoom")
	}
	for range 15 {
		frame()
	}
	a.pageNext.Click()
	for range 60 {
		frame()
	}
	left, ok, moving := a.cv.PDFView()
	if !ok || moving || left.Zoom <= fit || left.Y < 800 || a.doc.Dirty {
		t.Fatalf("unexpected reading state %+v", left)
	}
	a.goHome()
	wait()
	after, err := os.ReadFile(first)
	if err != nil || !bytes.Equal(before, after) || !marks.Of(first).Has("exam") {
		t.Fatal("reading changed the notebook or tags")
	}
	open("Other.pdf")
	frame()
	second := a.path
	if a.cv.Zoom != fit {
		t.Fatal("new PDF inherited the other notebook's zoom")
	}
	a.zoomOut.Click()
	for range 15 {
		frame()
	}
	z2 := a.cv.Zoom
	recent(first)
	got, _, _ := a.cv.PDFView()
	if got.Zoom != left.Zoom || math.Abs(float64(got.Y-left.Y)) > .01 {
		t.Fatalf("Recent: %+v want %+v", got, left)
	}
	recent(second)
	if a.cv.Zoom != z2 || z2 >= fit {
		t.Fatal("second PDF lost its own zoom")
	}
	// Simulate a new process with an empty metadata cache and no Home scan.
	a.flushPDFViews()
	root := a.cfg.Dir()
	config := os.Getenv("XDG_CONFIG_HOME")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := marks.Load(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", config)
	a = newSharedApp(t)
	a.cfg.SaveDir = root
	a.cv.Wake = nil
	open("Study.pdf")
	frame()
	if a.path != first || a.cv.Zoom != left.Zoom || a.cv.Current() != 1 {
		t.Fatalf("cold reopen: %s, %.3f, page %d", filepath.Base(a.path), a.cv.Zoom, a.cv.Current())
	}
	t.Logf("new %.2f%%; Study %.2f%% page 2; Other %.2f%%", fit*100, left.Zoom*100, z2*100)
}

// Drive actual tablet bars, including a bottom strip stacked above
// the page and zoom pills. The untouched first page must clear them.
func TestTabletPDFViewToolbars(t *testing.T) {
	for _, tc := range []struct {
		sz                             image.Point
		edge                           string
		dock, keep, showZoom, zoomLeft bool
		top                            int
	}{
		{image.Pt(800, 1280), "", false, false, false, false, 64},
		{image.Pt(800, 1280), "", true, false, false, false, 64},
		{image.Pt(800, 1280), "left", true, true, true, false, 64},
		{image.Pt(800, 1280), "right", true, true, true, false, 64},
		{image.Pt(1280, 800), "bottom", true, true, true, true, 64},
		{image.Pt(800, 450), "bottom", true, true, true, false, 64},
		{image.Pt(800, 400), "", true, false, false, false, 64},
	} {
		for _, wh := range [][2]float32{{595, 842}, {842, 595}} {
			a := newKeyApp(t, document.New()).App
			a.setDocument(document.NewPDFDocument("", [][2]float32{wh}), "")
			a.home = false
			a.cfg.PenDock, a.cfg.KeepButtons = tc.dock, tc.keep
			a.cfg.TabletLayout = settings.TabletLayout{Edge: tc.edge, AlwaysZoom: tc.showZoom, ZoomLeft: tc.zoomLeft}
			frame, _ := penDockTestFrames(tc.sz, func(gtx C) {
				drainBlocker(gtx)
				a.handleClicks(gtx)
				a.canvasArea(gtx)
			})
			z := a.cv.Zoom
			frame()
			if z != a.cv.Zoom || a.doc.Dirty {
				t.Fatal("opening frame moved or edited PDF")
			}
			scale := z * 100 / float32(uiScale)
			w, h := int(wh[0]*scale+.5), int(wh[1]*scale+.5)
			left := (tc.sz.X - w) / 2
			page := image.Rect(left, tc.top, left+w, tc.top+h)
			if page.Empty() || !page.In(image.Rectangle{Max: tc.sz}) {
				t.Fatalf("%+v: page clipped %v", tc, page)
			}
			for _, bar := range []image.Rectangle{a.lastDock, a.tourUI.actions, a.tourUI.menu, a.tourUI.zoom} {
				if page.Overlaps(bar) {
					t.Fatalf("%+v: page %v behind control %v", tc, page, bar)
				}
			}
			if tc.dock && left < 66 && tc.sz.Y >= 500 {
				t.Fatalf("PenDock obscures left page edge: %v", page)
			}
			if tc.dock && tc.sz.Y < 500 && page.Max.Y > tc.sz.Y-128 {
				t.Fatalf("horizontal PenDock obscures page: %v", page)
			}
		}
	}
}
