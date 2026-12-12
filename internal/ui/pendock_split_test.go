//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	stylus "dot/internal/input"
)

type penDockSplitHarness struct {
	dockFrameHarness
	peer *App
}

func newPenDockSplitHarness(t *testing.T, study bool) *penDockSplitHarness {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	doc := document.New()
	root := newKeyApp(t, doc).App
	peer := newKeyApp(t, document.New()).App
	root.cfg.PenDock = true
	root.cfg.HomeTourDone, peer.cfg.HomeTourDone = true, true
	root.cfg.SearchIntroDone, peer.cfg.SearchIntroDone = true, true
	root.lastAutosave, peer.lastAutosave = time.Now(), time.Now()
	root.results, peer.results = make(chan func(), 8), make(chan func(), 8)
	root.pane, peer.isPane = peer, true
	root.paneActive, root.splitFrac = true, .5
	root.cv.Input, peer.cv.Input = stylus.NewProviderFor(&fakeDockPen{hardware: true}), stylus.NewProviderFor(&fakeDockPen{hardware: true})
	root.cv.OnStylusStroke, peer.cv.OnStylusStroke = root.penDockFollowStroke, peer.penDockFollowStroke
	if study {
		var b bytes.Buffer
		p := doc.Pages[0]
		p.TopLayer().Items = append(p.TopLayer().Items, document.NewText(f32.Pt(60, 120), 22, document.Black, "Study reference: National Parks"))
		if err := export.PDF(&b, doc); err != nil {
			t.Fatal(err)
		}
		fp := filepath.Join(t.TempDir(), "study.pdf")
		if err := os.WriteFile(fp, b.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		root.setDocument(document.NewPDFDocument(fp, [][2]float32{{p.Width, p.Height}}), "")
		root.pane, root.paneActive = peer, true
		peer.pageNotesParent = root
		peer.path = filepath.Join(t.TempDir(), "study-notes.dott")
		root.pageNotes.page, root.pageNotes.narrowWriting = 1, true
		canvas.RenderPDFNow(fp, 0, 96)
	}
	h := &penDockSplitHarness{dockFrameHarness: dockFrameHarness{a: root, size: image.Pt(1200, 900), now: time.Now()}, peer: peer}
	h.frame()
	return h
}

func (h *penDockSplitHarness) frame() {
	h.now = h.now.Add(16 * time.Millisecond)
	h.ops.Reset()
	g := layout.Context{Now: h.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(h.size), Ops: &h.ops, Source: h.r.Source()}
	h.a.winTitle = h.a.baseName() + " — dot!"
	if h.a.home {
		h.a.winTitle = "Home — dot!"
	}
	drainBlocker(g)
	h.a.layoutWindow(g)
	h.r.Frame(&h.ops)
}

func (h *penDockSplitHarness) sendAt(k pointer.Kind, src pointer.Source, id pointer.ID, p image.Point) {
	var buttons pointer.Buttons
	if src == pointer.Mouse && k != pointer.Release {
		buttons = pointer.ButtonPrimary
	}
	h.r.Queue(pointer.Event{Kind: k, Source: src, Buttons: buttons, PointerID: id, Position: f32.Pt(float32(p.X), float32(p.Y)), Time: time.Duration(h.now.UnixNano())})
	h.frame()
}

func (h *penDockSplitHarness) tapAt(p image.Point) {
	h.sendAt(pointer.Press, pointer.Touch, 1, p)
	h.sendAt(pointer.Release, pointer.Touch, 1, p)
	h.frame()
}

func (h *penDockSplitHarness) assertOwner(t *testing.T, owner *App) {
	t.Helper()
	for _, side := range []*App{h.a, h.peer} {
		if side == owner {
			if side.penDock.railRect.Empty() || side.penDockInactive() {
				t.Fatalf("active pane missing its dock: right=%v", side == h.peer)
			}
		} else if !side.penDock.railRect.Empty() || !side.penDockInactive() || !side.home && !side.lastDock.Empty() {
			t.Fatalf("inactive pane still has writing chrome: right=%v dock=%v header=%v", side == h.peer, side.penDock.railRect, side.lastDock)
		}
	}
}

func TestTabletOnePenDockOrdinarySplit(t *testing.T) {
	h := newPenDockSplitHarness(t, false)
	a, b := h.a, h.peer
	h.assertOwner(t, b)
	if b.penDock.railRect.Max.X != h.size.X/2-5 {
		t.Fatal("the right owner's default dock did not anchor to the outside")
	}

	// With the right wheel open, the first pen stroke on the inactive
	// paper must still be drawn and move the dock only after pen-up.
	b.penDockToggleWheel(false)
	h.frame()
	p := image.Pt(290, 300)
	h.sendAt(pointer.Press, pointer.Mouse, 1, p)
	h.sendAt(pointer.Move, pointer.Mouse, 1, p.Add(image.Pt(30, 8)))
	if !b.penDock.wheel.open || !a.cv.InputActive() {
		t.Fatal("first contact lost its stroke or moved the old wheel early")
	}
	h.assertOwner(t, b)
	h.sendAt(pointer.Release, pointer.Mouse, 1, p.Add(image.Pt(35, 15)))
	h.frame()
	h.assertOwner(t, a)
	if b.penDock.wheel.open || !a.doc.Dirty || b.doc.Dirty {
		t.Fatal("handoff moved a submenu or modified the wrong notebook")
	}
	h.proof(t, "one-dock-split-left")
	// The one Undo button affects only the active notebook history.
	r := a.penDock.railRect
	h.tapAt(image.Pt(r.Min.X+r.Dx()/2, 48+r.Min.Y+4+22+44*dockUndo))
	if len(a.doc.Pages[0].TopLayer().Items) != 0 || b.doc.Dirty {
		t.Fatal("dock Undo didn't operate on the active notebook only")
	}

	// Explicit shared grip drag keeps its hold isolated and turns off
	// Follow on both canvases, without the default handoff saving an edge.
	a.cfg.PenDockFollow, b.cfg.PenDockFollow = true, true
	grip := a.penDock.gripRect.Min.Add(a.penDock.gripRect.Size().Div(2)).Add(image.Pt(0, 48))
	dest := image.Pt(h.size.X/2-80, grip.Y+18)
	h.sendAt(pointer.Press, pointer.Touch, 1, grip)
	h.sendAt(pointer.Move, pointer.Touch, 1, dest)
	h.assertOwner(t, a)
	h.sendAt(pointer.Release, pointer.Touch, 1, dest)
	h.frame()
	if a.cfg.PenDockEdge != "right" || b.cfg.PenDockEdge != "right" || a.cfg.PenDockFollow || b.cfg.PenDockFollow {
		t.Fatal("grip placement and Follow did not stay shared")
	}

	b.home = true
	a.paneActive = true // keyboard focus is on Home
	h.frame()
	h.assertOwner(t, a)
	b.home = false
	a.cfg.PenDock, b.cfg.PenDock = false, false
	h.frame()
	if !a.penDock.railRect.Empty() || !b.penDock.railRect.Empty() || a.lastDock.Empty() || b.lastDock.Empty() {
		t.Fatal("turning off PenDock must restore both standard tool controls")
	}
}

func TestTabletOnePenDockStudyAndNarrow(t *testing.T) {
	h := newPenDockSplitHarness(t, true)
	a, notes := h.a, h.peer
	h.assertOwner(t, notes)
	h.proof(t, "one-dock-study-notes")
	h.tapAt(image.Pt(300, 360))
	h.assertOwner(t, a)
	h.proof(t, "one-dock-study-pdf")
	h.size.X = 700
	h.frame()
	clickTab := func(title string) {
		t.Helper()
		tab, _ := paneTabBounds(&h.r, title)
		if tab.Empty() {
			t.Fatalf("missing tab %q", title)
		}
		h.tapAt(tab.Min.Add(tab.Size().Div(2)))
	}
	clickTab(notes.baseName())
	h.assertOwner(t, notes)
	h.proof(t, "one-dock-narrow-notes")
	clickTab(a.splitPDFTitle())
	h.assertOwner(t, a)
}

func TestTabletOnePenDockWaitsForBothPaneGestures(t *testing.T) {
	h := newPenDockSplitHarness(t, false)
	a, b := h.a, h.peer
	p := image.Pt(900, 290)
	h.sendAt(pointer.Press, pointer.Mouse, 1, p)
	h.sendAt(pointer.Move, pointer.Mouse, 1, p.Add(image.Pt(30, 8)))
	h.sendAt(pointer.Press, pointer.Touch, 2, image.Pt(300, 290))
	h.sendAt(pointer.Release, pointer.Touch, 2, image.Pt(300, 290))
	if !b.cv.InputActive() || !a.paneActive {
		t.Fatal("left tap moved dock while right pen still touched")
	}
	h.assertOwner(t, b)
	h.sendAt(pointer.Release, pointer.Mouse, 1, p.Add(image.Pt(30, 8)))
	h.frame()
	h.assertOwner(t, a)
	if a.doc.Dirty || !b.doc.Dirty {
		t.Fatal("scope of ink and finger navigation changed during handoff")
	}
}

func TestTabletPageNotesSwipeSelectsSinglePenDock(t *testing.T) {
	h := newPenDockSplitHarness(t, true)
	a, notes := h.a, h.peer
	drag := func(src pointer.Source, from, to image.Point) {
		h.sendAt(pointer.Press, src, 1, from)
		h.sendAt(pointer.Move, src, 1, from.Add(to.Sub(from).Div(2)))
		h.sendAt(pointer.Move, src, 1, to)
		h.sendAt(pointer.Release, src, 1, to)
	}
	assert := func(wantNotes bool) {
		t.Helper()
		if a.paneActive != wantNotes || a.pageNotes.narrowWriting != wantNotes || a.pane != notes {
			t.Fatalf("wanted notes active %t, actually %t", wantNotes, a.paneActive)
		}
		p := a
		if wantNotes {
			p = notes
		}
		h.assertOwner(t, p)
		_, selected := paneTabBounds(&h.r, notes.baseName())
		if selected != wantNotes {
			t.Fatalf("note tab selected=%t, want %t", selected, wantNotes)
		}
	}
	for _, width := range []int{1200, 540} {
		h.size.X = width
		h.frame()
		// Start inside the named tabs, not just in the unused header space.
		leftTab, _ := paneTabBounds(&h.r, a.splitPDFTitle())
		rightTab, _ := paneTabBounds(&h.r, notes.baseName())
		towardPDF := leftTab.Min.Add(leftTab.Size().Div(2))
		towardNotes := rightTab.Min.Add(rightTab.Size().Div(2))
		drag(pointer.Touch, towardPDF, towardPDF.Add(image.Pt(100, 2)))
		assert(false)
		drag(pointer.Touch, towardNotes, towardNotes.Add(image.Pt(-90, 2)))
		assert(true)
		// A vertical drag from the inactive tab must not synthesize a click.
		drag(pointer.Touch, towardPDF, towardPDF.Add(image.Pt(2, 70)))
		assert(true)
		drag(pointer.Mouse, towardNotes, towardNotes.Add(image.Pt(90, 0)))
		assert(true)
		// Two fingers on the tab strip do not change the selected pane.
		h.sendAt(pointer.Press, pointer.Touch, 1, towardNotes)
		h.sendAt(pointer.Press, pointer.Touch, 2, towardNotes.Add(image.Pt(50, 0)))
		h.sendAt(pointer.Move, pointer.Touch, 1, towardNotes.Add(image.Pt(90, 0)))
		h.sendAt(pointer.Release, pointer.Touch, 1, towardNotes.Add(image.Pt(90, 0)))
		h.sendAt(pointer.Release, pointer.Touch, 2, towardNotes.Add(image.Pt(50, 0)))
		assert(true)
		drag(pointer.Touch, image.Pt(10, towardNotes.Y), image.Pt(115, towardNotes.Y))
		assert(true)
	}
	// The PDF body retains horizontal panning even at non-fit zoom.
	leftTab, _ := paneTabBounds(&h.r, a.splitPDFTitle())
	h.tapAt(leftTab.Min.Add(leftTab.Size().Div(2)))
	assert(false)
	a.cv.ZoomBy(2.5)
	h.frame()
	before, _, _ := a.cv.PDFView()
	drag(pointer.Touch, image.Pt(400, 390), image.Pt(250, 390))
	after, _, _ := a.cv.PDFView()
	if before.X == after.X {
		t.Fatal("zoomed PDF no longer pans horizontally")
	}
	assert(false)
	drag(pointer.Touch, image.Pt(260, 620), image.Pt(264, 390))
	scrolled, _, _ := a.cv.PDFView()
	if after.Y == scrolled.Y {
		t.Fatal("PDF no longer scrolls vertically")
	}
	assert(false)
	h.sendAt(pointer.Press, pointer.Touch, 1, image.Pt(210, 470))
	h.sendAt(pointer.Press, pointer.Touch, 2, image.Pt(320, 470))
	h.sendAt(pointer.Move, pointer.Touch, 1, image.Pt(175, 470))
	h.sendAt(pointer.Move, pointer.Touch, 2, image.Pt(355, 470))
	h.sendAt(pointer.Release, pointer.Touch, 1, image.Pt(175, 470))
	h.sendAt(pointer.Release, pointer.Touch, 2, image.Pt(355, 470))
	if a.cv.Zoom <= scrolled.Zoom {
		t.Fatal("PDF no longer pinch-zooms")
	}
	assert(false)
}
