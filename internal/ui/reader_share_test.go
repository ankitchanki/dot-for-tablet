//go:build tabletpreview

package ui

import (
	"dot/internal/canvas"
	"errors"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"dot/internal/document"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestTabletReaderShareUsesCurrentPageAndExplicitConfirmation(t *testing.T) {
	d := document.New()
	d.Pages = append(d.Pages, d.Pages[0].Snapshot())
	a := newKeyApp(t, d).App
	a.cfg.KeepButtons = true
	// The header uses this same widget, independent of its visual labels.
	a.exportUI.shareButton.Click()
	var ops op.Ops
	a.readerShareButton(C{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(60, 60))}, false)
	if !a.exportUI.on || !a.exportUI.shareMode || a.exportUI.pending != nil {
		t.Fatal("Share should open options without delivering anything")
	}
	pages, _ := a.exportPages()
	if len(pages) != 1 || pages[0] != a.cv.Current() {
		t.Fatalf("share defaults to current page, got %v", pages)
	}
	a.cancelExport()
	a.exportPDF()
	if !a.exportUI.on || a.exportUI.shareMode || a.exportUI.mode != exportAll {
		t.Fatal("Share changed normal PDF export")
	}
}

func TestTabletReaderShareStagingAndFilename(t *testing.T) {
	dir := t.TempDir()
	data := []byte("%PDF-copy\n%%EOF")
	p, err := stageReaderShare(dir, data)
	if err != nil {
		t.Fatal(err)
	}
	a, err := os.ReadFile(p)
	if err != nil || string(a) != string(data) {
		t.Fatalf("copy mismatch: %v", err)
	}
	if !regexp.MustCompile(`^[a-f0-9]{32}\.pdf$`).MatchString(filepath.Base(p)) {
		t.Fatalf("unexpected provider token: %q", p)
	}
	fi, err := os.Stat(p)
	if err != nil || fi.Mode().Perm() != 0600 {
		t.Fatalf("staged copy is not private: %v", err)
	}
	if _, err := stageReaderShare(dir, nil); err == nil {
		t.Fatal("empty copy accepted")
	}
	if n := readerShareName("MY\\NOTE\n\u202e.pdf"); n != "MYNOTE.pdf" {
		t.Fatalf("unsafe share name retained: %q", n)
	}
}

func TestTabletSharePopoverFollowsHeaderAndKeepsReaderVisible(t *testing.T) {
	d := document.New()
	d.Pages = append(d.Pages, d.Pages[0].Snapshot())
	a := newKeyApp(t, d).App
	a.results = make(chan func(), 8)
	a.cfg.PenDock = true
	priorTheme := lightTheme
	defer applyTheme(priorTheme, a.th)
	applyTheme(true, a.th)
	a.cv.Zoom = 1.18
	a.path = "/tmp/Sample notebook for Share.dott"
	var r input.Router
	var rendered *op.Ops
	var size = image.Pt(1120, 660)
	frame, tap := penDockTestFramesWithRouter(&r, size, func(g C) {
		a.drainResults()
		drainBlocker(g)
		a.handleClicks(g)
		fill(g, canvas.DeskColor)
		a.canvasArea(g)
		a.exportDialog(g)
		rendered = g.Ops
	})
	tapRect := func(rect image.Rectangle) {
		t.Helper()
		if rect.Empty() {
			t.Fatal("control is missing")
		}
		tap(rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2)
	}
	beforePage, beforeZoom := a.cv.Current(), a.cv.Zoom
	tapRect(a.exportUI.sharePopover.anchor)
	for range 12 {
		frame()
	}
	p := &a.exportUI.sharePopover
	if !a.exportUI.on || !a.exportUI.shareMode || p.panel.Empty() ||
		p.panel.Min.Y < p.anchor.Max.Y || p.panel.Min.X < size.X/2 ||
		p.panel.Dx() > 344 || p.panel.Dy() > 235 || !p.panel.In(image.Rectangle{Max: size}) {
		t.Fatalf("share not a compact anchored panel: %v anchor %v", p.panel, p.anchor)
	}
	if a.cv.Current() != beforePage || a.cv.Zoom != beforeZoom {
		t.Fatal("opening share changed the reader")
	}
	if path := os.Getenv("DOT_SHARE_PANEL_PROOF"); path != "" {
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Fatal(err)
		}
		defer win.Release()
		if err = win.Frame(rendered); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: size})
		if err = win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		if pix := img.RGBAAt(10, 500); pix.R != canvas.DeskColor.R || pix.G != canvas.DeskColor.G || pix.B != canvas.DeskColor.B {
			t.Fatalf("unexpected scrim outside the Share panel: %v != %v", pix, canvas.DeskColor)
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
			t.Fatal(err)
		}
	}
	a.exportUI.modes[exportRange].Click()
	frame()
	if a.exportUI.mode != exportRange || a.exportUI.pending != nil {
		t.Fatal("selecting Range started an export")
	}
	p.advanced.Click()
	frame()
	if !p.more || p.panel.Dy() > 450 || !p.panel.In(image.Rectangle{Max: size}) {
		t.Fatalf("expanded options out of bounds: %v", p.panel)
	}
	// Outside tap dismisses without also touching or panning the PDF.
	tap(100, 480)
	if a.exportUI.on || !p.panel.Empty() || a.cv.Current() != beforePage || a.cv.Zoom != beforeZoom {
		t.Fatal("outside tap changed the page or failed to dismiss")
	}
}
func TestTabletSharePopoverSmallBoundsAndReducedMotion(t *testing.T) {
	g := C{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(238, 238))}
	r := readerSharePanelRect(g, image.Rect(174, 15, 212, 51), true, true)
	if r.Empty() || !r.In(image.Rect(10, 10, 228, 228)) || r.Dx() != 218 {
		t.Fatalf("narrow split/portrait fallback %v", r)
	}
	now := time.Now()
	if a, s := readerShareEntranceFrame(now, now, true); a != 1 || s != 0 {
		t.Fatal("animation enabled in reduced-motion mode")
	}
	if a, s := readerShareEntranceFrame(now.Add(40*time.Millisecond), now, false); a <= 0 || a >= 1 || s <= 0 || s >= 1 {
		t.Fatal("animation did not ease")
	}
	if a, s := readerShareEntranceFrame(now.Add(time.Second), now, false); a != 1 || s != 0 {
		t.Fatal("animation never finished")
	}
}
