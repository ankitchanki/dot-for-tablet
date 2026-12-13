//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"dot/internal/canvas"
)

func TestPenDockTopToolbarUsesRealDrawingTools(t *testing.T) {
	h := testCrescentHarness(t)
	a := h.a
	a.cfg.PenDockEdge = "top"
	h.frame()
	p := &a.penDock
	if !p.topTools || p.railRect.Dx() <= p.railRect.Dy() {
		t.Fatalf("top must render a single horizontal rail, got %v", p.railRect)
	}
	for _, id := range []int{dockPen, dockHighlight, dockErase, dockLasso, dockShape, dockText, dockArrow, dockFill, dockLaser, dockPan, dockUndo, dockRedo, dockHide} {
		if p.topToolMask&(1<<id) == 0 {
			t.Fatalf("wide top rail missing %s", penDockLabels[id])
		}
	}
	h.proof(t, "pendock-top-drawing-tools")
	h.semanticTap(t, "Lasso selection")
	if a.cv.Tool != canvas.Select || a.arrowSel || a.doc.Dirty {
		t.Fatal("Lasso did not select the real tool or it drew on the page")
	}
	h.semanticTap(t, "Select objects")
	if a.cv.Tool != canvas.Select || !a.arrowSel || a.doc.Dirty {
		t.Fatal("object selection did not reach the native tool")
	}
	h.semanticTap(t, "Text")
	if a.cv.Tool != canvas.Text {
		t.Fatal("Text did not select the native tool")
	}
	h.semanticTap(t, "Pen")
	if a.cv.Tool != canvas.Pen || !p.wheel.open || p.wheel.arcs[0].n == 0 {
		t.Fatal("Pen lost its nib-first arc when docked at the top")
	}
}

func TestPenDockTopOverflowDoesNotOpenDuplicateToolbar(t *testing.T) {
	h := testCrescentHarness(t)
	h.size = image.Pt(366, 680)
	a := h.a
	a.cfg.PenDockEdge = "top"
	h.frame()
	p := &a.penDock
	if !p.topTools || p.topToolMask&(1<<dockLasso) == 0 || p.topToolMask&(1<<dockText) != 0 {
		t.Fatalf("expected core controls and Text in overflow at %d wide, mask %b", h.size.X, p.topToolMask)
	}
	a.showMenu = true
	frame, _ := penDockTestFrames(h.size, func(g C) {
		drainBlocker(g)
		a.tabletReaderExtraActions(g)
		a.penDockView(g)
	})
	frame()
	p.navTools.Click() // the redundant side-dock entry should not be wired here
	frame()
	if p.fullTools || !a.showMenu {
		t.Fatal("Top More opened the redundant drawing toolbar")
	}
	p.overflow[dockText].Click()
	frame()
	if a.cv.Tool != canvas.Text || p.fullTools || a.showMenu {
		t.Fatal("top overflow failed to activate Text directly")
	}
}
