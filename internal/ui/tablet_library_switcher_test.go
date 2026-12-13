//go:build tabletpreview

package ui

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

type librarySwitchHarness struct {
	a   *App
	r   input.Router
	ops op.Ops
	now time.Time
}

func (h *librarySwitchHarness) frame() {
	h.a.drainResults()
	h.ops.Reset()
	h.now = h.now.Add(time.Second / 60)
	s := image.Pt(920, 660)
	g := C{Ops: &h.ops, Source: h.r.Source(), Now: h.now, Constraints: layout.Exact(s), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	drainBlocker(g)
	h.a.handleClicks(g)
	h.a.canvasArea(g)
	h.r.Frame(&h.ops)
}

func (h *librarySwitchHarness) event(kind pointer.Kind, src pointer.Source, id pointer.ID, pen bool, x, y int) {
	h.r.Queue(pointer.Event{Kind: kind, Source: src, PointerID: id, PenHover: pen, Position: f32.Pt(float32(x), float32(y)), Time: time.Duration(h.now.UnixNano())})
	h.frame()
}

func (h *librarySwitchHarness) tap(x, y int) {
	h.event(pointer.Press, pointer.Touch, 7, false, x, y)
	h.event(pointer.Release, pointer.Touch, 7, false, x, y)
	h.frame()
}

func TestTabletLibrarySwitcherHoverHoldAndTap(t *testing.T) {
	a := newSharedApp(t)
	a.home, a.cfg.PenDock = false, true
	path := filepath.Join(a.cfg.Dir(), "Table of contents.dott")
	target := document.New()
	target.Pages[0].Height = 555
	if err := reserveNotebookSave(path)(target); err != nil {
		t.Fatal(err)
	}
	a.cfg.Recent = []string{path}
	a.results = make(chan func(), 10)
	a.homeUI.cache = map[string]*noteInfo{path: {path: path, name: "Table of contents"}}
	a.homeUI.all = []*noteInfo{a.homeUI.cache[path]}
	h := &librarySwitchHarness{a: a, now: time.Now()}
	h.frame()
	for _, pen := range []bool{false, true} {
		id := pointer.ID(5)
		if pen {
			id |= 0x8000
		}
		h.event(pointer.Move, pointer.Mouse, id, pen, 27, 30)
		s := &a.librarySwitch
		if !s.opened || s.rect.Empty() || a.home || a.path != "" {
			t.Fatalf("hover pen=%v navigated or did not open: %+v", pen, s)
		}
		h.event(pointer.Move, pointer.Mouse, id, pen, s.rect.Min.X+80, s.rect.Min.Y+44)
		for range 28 {
			h.frame()
		}
		if !s.opened || a.home {
			t.Fatal("pointer could not travel into drawer")
		}
		// A quick pass over the tab must not replace recents. A deliberate
		// hover exposes the full list without opening the hovered notebook.
		s.allFiles = false
		h.event(pointer.Move, pointer.Mouse, id, pen, s.rect.Min.X+122, s.rect.Min.Y+56)
		if s.allFiles {
			t.Fatal("tab switched before hover dwell")
		}
		h.event(pointer.Move, pointer.Mouse, id, pen, s.rect.Min.X+57, s.rect.Min.Y+96)
		for range 12 {
			h.frame()
		}
		if s.allFiles || !s.opened || a.path != "" {
			t.Fatal("transient hover switched tabs or navigated")
		}
		h.event(pointer.Move, pointer.Mouse, id, pen, s.rect.Min.X+122, s.rect.Min.Y+56)
		for range 12 {
			h.frame()
		}
		if !s.allFiles || !s.opened || a.path != "" {
			t.Fatalf("tab hover pen=%v did not show all files in place", pen)
		}
		h.event(pointer.Move, pointer.Mouse, id, pen, s.rect.Min.X+57, s.rect.Min.Y+96)
		for range 28 {
			h.frame()
		}
		if !s.allFiles || !s.opened || a.path != "" {
			t.Fatal("hovering an all-files row must not dismiss or navigate")
		}
		h.event(pointer.Move, pointer.Mouse, id, pen, 400, 100)
		for range 28 {
			h.frame()
		}
		if s.opened {
			t.Fatal("hover drawer did not close")
		}
	}
	h.event(pointer.Press, pointer.Touch, 8, false, 27, 30)
	for range 32 {
		h.frame()
	}
	if !a.librarySwitch.heldOpen || a.home {
		t.Fatal("hold must open only the drawer")
	}
	h.event(pointer.Release, pointer.Touch, 8, false, 27, 30)
	for range 3 {
		h.frame()
	}
	if !a.librarySwitch.heldOpen || a.home {
		t.Fatal("releasing a hold went Home")
	}
	r := a.librarySwitch.rect
	h.tap(r.Min.X+38, r.Min.Y+56) // Recent
	if a.librarySwitch.allFiles {
		t.Fatal("Recent tab did not open")
	}
	h.tap(r.Min.X+122, r.Min.Y+56) // All notebooks
	if !a.librarySwitch.allFiles {
		t.Fatal("All notebooks tab did not open")
	}
	h.tap(r.Min.X+57, r.Min.Y+96) // first cached Library row
	deadline := time.Now().Add(5 * time.Second)
	for a.path != path && time.Now().Before(deadline) {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	if a.path != path || a.doc.Pages[0].Height != 555 || a.home {
		t.Fatalf("row did not open: %q %q", a.path, a.toast)
	}
	h.tap(27, 30)
	if !a.home {
		t.Fatal("ordinary Back tap no longer opens Home")
	}
}

func TestTabletLibrarySwitchSavesBeforeReplacingNotebook(t *testing.T) {
	a := newSharedApp(t)
	a.home = false
	a.results = make(chan func(), 10)
	old := filepath.Join(a.cfg.Dir(), "First.dott")
	next := filepath.Join(a.cfg.Dir(), "Second.dott")
	if err := reserveNotebookSave(next)(document.New()); err != nil {
		t.Fatal(err)
	}
	a.path = old
	// Reserve a pending autosave before the final edit. Complete it after
	// switching, to model a slow PDF thumbnail/encoding worker.
	olderSnapshot := a.doc.Snapshot()
	olderAutoSave := reserveNotebookSave(old)
	a.doc.Pages[0].Height = 382
	a.doc.Dirty = true
	initial := a.doc
	a.openLibrarySibling(next)
	if a.doc != initial || a.loading == "" {
		t.Fatal("opened another notebook before save")
	}
	select {
	case f := <-a.results:
		f()
	case <-time.After(5 * time.Second):
		t.Fatal("save hung")
	}
	saved, err := document.OpenFile(old)
	if err != nil || saved.Pages[0].Height != 382 {
		t.Fatalf("edits not saved: %v", err)
	}
	select {
	case f := <-a.results:
		f()
	case <-time.After(5 * time.Second):
		t.Fatal("open hung")
	}
	if a.path != next || a.doc == initial {
		t.Fatal("saved but did not switch")
	}
	if err := olderAutoSave(olderSnapshot); err != errSaveSuperseded {
		t.Fatalf("an older autosave was not discarded: %v", err)
	}
	saved, err = document.OpenFile(old)
	if err != nil || saved.Pages[0].Height != 382 {
		t.Fatalf("older autosave overwrote final notebook after switching: %v", err)
	}
}
