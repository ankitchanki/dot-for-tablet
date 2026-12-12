//go:build android || tabletpreview

package ui

import "time"

type penDockFollow struct {
	edge        string
	candidate   int
	strokes     int
	last, moved time.Time
}

func (a *App) penDockFollowRows(r []setting) []setting {
	if !a.cfg.PenDock {
		return r
	}
	r = append(r, setting{"Follow pen", "Moves after repeated stylus writing on one side. Drag the grip to take over.", func(g C) D {
		return a.onOff(g, &a.penDock.follow, "Follow pen")
	}})
	if launchCirclet != nil {
		r = append(r, setting{"Circle to Search shortcut", "One tap from PenDock. Requires the Circlet companion app.", func(g C) D {
			return a.onOff(g, &a.penDock.circlet, "Circle to Search shortcut")
		}})
	}
	return r
}

func (a *App) penDockFollowStroke(from, to float32, at time.Time) {
	p := &a.penDock
	if !a.cfg.PenDock || !a.cfg.PenDockFollow || p.drag.down || p.wheel.open || p.collapsed {
		return
	}
	f := &p.followState
	side := 0
	if from < .40 && to < .40 {
		side = -1
	}
	if from > .60 && to > .60 {
		side = 1
	}
	if side == 0 {
		f.candidate, f.strokes = 0, 0
		return
	}
	if f.candidate != side || at.Sub(f.last) > 4*time.Second {
		f.candidate, f.strokes = side, 0
	}
	f.last, f.strokes = at, f.strokes+1
	if f.strokes < 3 || (!f.moved.IsZero() && at.Sub(f.moved) < 1800*time.Millisecond) {
		return
	}
	edge := "left"
	if side > 0 {
		edge = "right"
	}
	if f.edge != edge {
		f.edge, f.moved = edge, at
		if edge == "right" {
			diagnosticPenDockEvent("pendock.follow.right", false)
		} else {
			diagnosticPenDockEvent("pendock.follow.left", false)
		}
	}
}
