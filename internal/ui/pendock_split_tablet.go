//go:build android || tabletpreview

package ui

import (
	"image"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/op"
)

// Each canvas keeps its own selected writing tool and undo history, but
// the window gives only one canvas the visible dock at a time.
type penDockSplit struct {
	peer        *App
	inactive    bool
	pendingSide int
	pendingAt   time.Duration
}

func (a *App) configurePenDockSplit(p *App, narrow bool) {
	d := &a.penDock.split
	if p == nil {
		*d = penDockSplit{}
		return
	}
	if d.peer != p {
		d.peer, p.penDock.split.peer = p, a
		p.cfg.PenDock = a.cfg.PenDock
		p.penDock.collapsed = a.penDock.collapsed
		a.sharePenDockPlacement()
	}
	if !a.cfg.PenDock && !p.cfg.PenDock {
		for _, side := range [2]*App{a, p} {
			side.setPenDockInactive(false)
			dock := &side.penDock
			dock.railRect, dock.gripRect = image.Rectangle{}, image.Rectangle{}
		}
		d.pendingSide = 0
		return
	}
	right := a.paneActive
	if narrow {
		d.pendingSide = 0
	} else {
		switch {
		case a.home && !p.home:
			right = true
		case !a.home && p.home:
			right = false
		}
	}
	a.setPenDockInactive(right)
	p.setPenDockInactive(!right)
}

func (a *App) setPenDockInactive(inactive bool) {
	p := &a.penDock
	if p.split.inactive == inactive {
		return
	}
	p.split.inactive = inactive
	if !inactive {
		return
	}
	// Never transfer open submenus or captured grip/arc pointers to
	// another canvas. The new owner exposes its own current tool.
	p.wheel.open, p.fullTools = false, false
	a.showStyle = false
	p.drag = penDockDrag{}
	p.followState.strokes = 0
	p.railRect, p.gripRect = image.Rectangle{}, image.Rectangle{}
	if a.cfg.PenDock {
		a.lastDock = image.Rectangle{}
	}
}

func (a *App) penDockInactive() bool {
	return a.cfg.PenDock && a.penDock.split.inactive
}

func (a *App) noteSplitPointer(e pointer.Event, right bool) {
	if !a.cfg.PenDock {
		a.paneActive = right
		a.penDock.split.pendingSide = 0
		return
	}
	d := &a.penDock.split
	if d.pendingSide != 0 && e.Time < d.pendingAt {
		return
	}
	d.pendingAt = e.Time
	d.pendingSide = -1
	if right {
		d.pendingSide = 1
	}
}

func (a *App) penDockInputActive() bool {
	if a.penDock.writing.drag {
		return true
	}
	p := &a.penDock
	return a.cv.InputActive() || p.drag.down ||
		p.wheel.open && (p.wheel.arcs[0].pressed || p.wheel.arcs[1].pressed)
}

// Run after both canvas layouts. Their routes have consumed any current
// press/release, so an ink stroke or pinch can finish before tools move.
// No pointer is captured here: the first stroke on the other pane is ink.
func (a *App) settleSplitPenDock(gtx C, p *App) {
	d := &a.penDock.split
	if d.pendingSide == 0 || !a.cfg.PenDock {
		return
	}
	if a.penDockInputActive() || p.penDockInputActive() {
		return
	}
	right := d.pendingSide > 0
	d.pendingSide = 0
	if a.paneActive != right {
		a.paneActive = right
		if a.pageNotesActive() {
			a.pageNotes.narrowWriting = right
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// selectSplitDockTab is also used before a narrow layout swaps the
// visible canvas. Do not hide a canvas in the middle of its gesture.
func (a *App) selectSplitDockTab(right bool) bool {
	if a.pane != nil && a.cfg.PenDock && (a.penDockInputActive() || a.pane.penDockInputActive()) {
		return false
	}
	a.paneActive = right
	a.penDock.split.pendingSide = 0
	return true
}
