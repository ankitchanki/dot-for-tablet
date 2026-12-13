//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"dot/internal/document"
	"dot/internal/settings"
)

func TestTabletPagesDropDownKeepsPenDock(t *testing.T) {
	for _, tc := range []struct {
		name      string
		sz        image.Point
		dock      string
		custom    settings.TabletLayout
		fullTools bool
	}{
		{name: "left-rail", sz: image.Pt(1130, 760), dock: "left"},
		{name: "right-rail", sz: image.Pt(770, 680), dock: "right"},
		{name: "portrait-controls", sz: image.Pt(480, 800), dock: "right", fullTools: true},
		{name: "custom-tools", sz: image.Pt(800, 650), dock: "left", fullTools: true, custom: settings.TabletLayout{Edge: "bottom"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newKeyApp(t, document.New()).App
			a.cfg.KeepButtons, a.cfg.PenDock = true, true
			a.cfg.PenDockEdge = tc.dock
			a.cfg.TabletLayout = tc.custom
			a.penDock.fullTools = tc.fullTools
			frame, tap := penDockTestFrames(tc.sz, func(g C) { drainBlocker(g); a.handleClicks(g); a.canvasArea(g) })
			frame()
			s := &a.pagesPopup
			if s.anchor.Empty() || s.anchor.Min.X+s.anchor.Dx()/2 < tc.sz.X/2 {
				t.Fatalf("Pages target not on right: %v", s.anchor)
			}
			c := s.anchor.Min.Add(s.anchor.Size().Div(2))
			tap(c.X, c.Y)
			if !a.showPages || s.panel.Empty() {
				t.Fatalf("Pages button didn't open right dropdown: %v %v", s.anchor, s.panel)
			}
			r := s.panel
			if r.Min.Y < s.anchor.Max.Y || r.Min.X+r.Dx()/2 < tc.sz.X/2 || r.Dy() > 356 || !r.In(image.Rectangle{Max: tc.sz}) {
				t.Fatalf("not a compact anchored dropdown: anchor=%v popup=%v controls=%v", s.anchor, r, s.actionsRail)
			}
			dock := a.penDockRailRect()
			if tc.custom != (settings.TabletLayout{}) {
				// custom rail coordinates are local to the free inner slot;
				// the panel still must leave both dock interaction and tray accessible.
				if !a.barUI.custom {
					t.Fatal("custom scene not tested")
				}
			}
			if a.penDock.railRect.Empty() || tc.custom == (settings.TabletLayout{}) && r.Overlaps(dock) {
				t.Fatalf("PenDock is hidden or covered: %v %v", r, dock)
			}
			tap(c.X, c.Y)
			if a.showPages || !s.panel.Empty() {
				t.Fatal("Pages button didn't close popup")
			}
		})
	}
}

func TestTabletPageHoverOnlyPreviewsAndTapNavigates(t *testing.T) {
	d := document.New()
	p := d.Pages[0]
	p.Width, p.Height = 595, 842
	for i := 0; i < 8; i++ {
		q := document.New().Pages[0]
		q.Width, q.Height = 595, 842
		d.Pages = append(d.Pages, q)
	}
	a := newKeyApp(t, d).App
	a.cfg.PenDock = true
	a.thumbs.Axis = layout.Vertical
	a.thumbs.Position.First = 4 // hover a thumbnail beyond the visible document page
	r := new(input.Router)
	frame, tap := penDockTestFramesWithRouter(r, image.Pt(940, 650), func(g C) { drainBlocker(g); a.handleClicks(g); a.canvasArea(g) })
	s := &a.pagesPopup
	c := s.anchor.Min.Add(s.anchor.Size().Div(2))
	tap(c.X, c.Y)
	if s.panel.Empty() {
		t.Fatal("no dropdown")
	}
	before := a.cv.Current()
	spot := image.Pt(s.panel.Min.X+s.panel.Dx()/2, s.panel.Min.Y+135)
	send := func(pos image.Point, pen bool) {
		pid := pointer.ID(51)
		if pen {
			pid |= 0x8000
		}
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: pid, PenHover: pen, Position: f32.Pt(float32(pos.X), float32(pos.Y))})
		frame()
	}
	for _, pen := range []bool{false, true} {
		send(spot, pen)
		if s.preview.Empty() || s.sample < 0 || a.cv.Current() != before {
			t.Fatalf("hover pen=%v sample=%d preview=%v current=%d before=%d", pen, s.sample, s.preview, a.cv.Current(), before)
		}
		send(image.Pt(220, 40), pen)
		if !s.preview.Empty() {
			t.Fatalf("hover preview stayed open: %v", s.preview)
		}
	}
	send(spot, false)
	page := s.sample
	if page < 0 || page == before {
		t.Fatalf("need a different page; peek=%d before=%d", page, before)
	}
	tap(spot.X, spot.Y)
	for range 100 {
		frame()
	}
	if a.cv.Current() != page {
		t.Fatalf("tap didn't navigate to %d, current=%d", page, a.cv.Current())
	}
	if d.Dirty {
		t.Fatal("page controls painted on the document")
	}
}

func TestTabletReaderPagesShortcutsAndAdd(t *testing.T) {
	doc := document.New()
	a := newKeyApp(t, doc).App
	a.cfg.PenDock, a.showPages = true, true
	r := new(input.Router)
	frame, tap := penDockTestFramesWithRouter(r, image.Pt(1200, 740), func(g C) {
		drainBlocker(g)
		a.recallEntryClicks(g)
		a.handleClicks(g)
		a.canvasArea(g)
	})
	press := func(label string) {
		t.Helper()
		box := tabletNamedControl(r, label)
		if box.Empty() || !box.In(a.pagesPopup.panel) {
			t.Fatalf("missing or clipped: %s=%v tray=%v", label, box, a.pagesPopup.panel)
		}
		p := box.Min.Add(box.Size().Div(2))
		tap(p.X, p.Y)
	}
	tap(a.pagesPopup.panel.Min.X+a.pagesPopup.panel.Dx()/2, a.pagesPopup.panel.Min.Y+80)
	if a.pdfHighlights.active || doc.Dirty {
		t.Fatal("highlight control should be disabled on a plain notebook")
	}
	press("My chapters")
	if !a.chapters.on || a.cv.Current() != 0 || doc.Dirty {
		t.Fatal("chapters shortcut failed or modified the current page")
	}
	press("My chapters")
	if a.chapters.on {
		t.Fatal("chapters did not close")
	}
	press("Revision cards")
	if a.recall.mode != recallReview {
		t.Fatal("revision card shortcut did not open review")
	}
	a.recall.mode = recallOff
	frame()
	press("Add page")
	if len(doc.Pages) != 2 || !doc.Dirty {
		t.Fatal("add did not use the ordinary notebook page operation")
	}
	press("Close pages")
	if a.showPages || !a.pagesPopup.panel.Empty() {
		t.Fatal("close did not dismiss the right tray")
	}
}
