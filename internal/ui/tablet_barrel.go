//go:build (android && dottablet) || tabletpreview

package ui

import (
	"image"
	"sync/atomic"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/settings"
)

const (
	barrelCancel = iota
	barrelPress
	barrelRelease
)

const (
	barrelHoldLimit = 210 * time.Millisecond
	barrelDoubleGap = 330 * time.Millisecond
)

var tabletBarrelInbox = barrelInbox{events: make(chan barrelEvent, 16)}

type barrelEvent struct {
	kind, button, device int
	tick                 int64 // Android uptime in milliseconds
	at                   time.Time
	pos                  image.Point
}

type barrelInbox struct {
	armed, overflow, seen atomic.Bool
	events                chan barrelEvent
}

func (b *barrelInbox) offer(kind, button, device int, tick int64, pos image.Point) {
	select {
	case b.events <- barrelEvent{kind, button, device, tick, time.Now(), pos}:
	default:
		// Discard all input after overflow; a missing release must never
		// accidentally produce a late Undo or change the selected tool.
		b.overflow.Store(true)
	}
}

type barrelRecognizer struct {
	press, single barrelEvent
}

func (r *barrelRecognizer) expire(now time.Time) (int, time.Time) {
	if !r.press.at.IsZero() {
		limit := r.press.at.Add(barrelHoldLimit)
		if !now.Before(limit) {
			*r = barrelRecognizer{}
			return 0, time.Time{}
		}
		return 0, limit
	}
	if r.single.at.IsZero() {
		return 0, time.Time{}
	}
	deadline := r.single.at.Add(barrelDoubleGap)
	if now.Before(deadline) {
		return 0, deadline
	}
	*r = barrelRecognizer{}
	return 1, time.Time{}
}

func (r *barrelRecognizer) update(e barrelEvent, double bool) int {
	if e.kind == barrelCancel || e.button != 32 && e.button != 64 || e.tick < 0 {
		*r = barrelRecognizer{}
		return 0
	}
	same := func(p barrelEvent) bool { return e.button == p.button && e.device == p.device }
	if e.kind == barrelPress {
		// Two concurrently held buttons are not two taps.
		if !r.press.at.IsZero() || !r.single.at.IsZero() && !same(r.single) {
			*r = barrelRecognizer{}
			return 0
		}
		count, _ := r.expire(e.at)
		r.press = e
		return count
	}
	if e.kind != barrelRelease || r.press.at.IsZero() || !same(r.press) ||
		e.tick < r.press.tick || e.tick-r.press.tick > barrelHoldLimit.Milliseconds() {
		*r = barrelRecognizer{}
		return 0
	}
	r.press = barrelEvent{}
	if !double {
		return 1
	}
	if !r.single.at.IsZero() {
		first := r.single
		*r = barrelRecognizer{}
		if e.tick >= first.tick && e.tick-first.tick <= barrelDoubleGap.Milliseconds() {
			return 2
		}
		// A second tap taking longer than the measured double window
		// never applies either shortcut while a button is held.
		return 0
	}
	r.single = e
	return 0
}

type tabletBarrelUI struct {
	tapButtons     [2][4]widget.Clickable
	beforeEraser   canvas.Tool
	hasBefore      bool
	recognizer     barrelRecognizer
	owner          *App
	doc            *document.Document
	page           int
	single, double string
}

var barrelActions = [...]struct{ value, label string }{{"", "Off"}, {"eraser", "Toggle eraser"}, {"undo", "Undo"}, {"quick", "Quick tools"}}

func validBarrelAction(v string) string {
	for _, item := range barrelActions {
		if item.value == v {
			return v
		}
	}
	return ""
}

func (a *App) tabletDoubleAction() string {
	if a.cfg.StylusDoubleTap == "" && a.cfg.StylusSingleTap == "" {
		return "quick"
	}
	return validBarrelAction(a.cfg.StylusDoubleTap)
}
func (a *App) tabletBarrelSettingsRows(rows []setting) []setting {
	makeRow := func(which int) layout.Widget {
		return func(g C) D {
			pref := a.cfg.StylusSingleTap
			if which == 1 {
				pref = a.tabletDoubleAction()
			}
			pref = validBarrelAction(pref)
			var buttons [len(barrelActions)]layout.Widget
			for i, item := range barrelActions {
				if which == 0 && item.value == "quick" {
					buttons[i] = func(C) D { return D{} }
					continue
				}
				i, item := i, item
				buttons[i] = func(g C) D {
					prefix := "Single tap"
					if which == 1 {
						prefix = "Double tap"
					}
					d := recordWidget(g, func(g C) D { return a.chip(g, &a.barrelUI.tapButtons[which][i], item.label, pref == item.value) })
					defer clip.Rect{Max: d.dims.Size}.Push(g.Ops).Pop()
					semantic.DescriptionOp(prefix + " · " + item.label).Add(g.Ops)
					d.call.Add(g.Ops)
					return d.dims
				}
			}
			return flow(g, buttons[:]...)
		}
	}
	return append(rows,
		setting{"Stylus button · single tap", "Use a side button while hovering. Only works if Android delivers the button events. Normal writing and hold-to-erase stay unchanged.", makeRow(0)},
		setting{"Stylus button · double tap", "Double-press while hovering. If Android reserves the shortcut, the edge PenDock tools still work.", makeRow(1)})
}

func (a *App) tabletBarrelSettingsClicks(gtx C) {
	root := a
	if a.backupParent != nil {
		root = a.backupParent
	}
	for which := range a.barrelUI.tapButtons {
		for i, choice := range barrelActions {
			if which == 0 && choice.value == "quick" {
				continue
			}
			if !a.barrelUI.tapButtons[which][i].Clicked(gtx) {
				continue
			}
			for _, p := range []*App{root, root.pane} {
				if p == nil {
					continue
				}
				if which == 0 {
					p.cfg.StylusSingleTap = choice.value
				} else {
					p.cfg.StylusDoubleTap = choice.value
					if choice.value == "" {
						p.cfg.StylusDoubleTap = "off"
					}
				}
			}
			if err := settings.Save(root.collectSettings()); err != nil {
				a.notify("Couldn't save the stylus button shortcut.")
			}
		}
	}
}

func (a *App) pollTabletBarrel(gtx C) {
	owner := a
	if a.pane != nil && a.paneActive {
		owner = a.pane
	}
	single, double := validBarrelAction(a.cfg.StylusSingleTap), a.tabletDoubleAction()
	if single == "quick" {
		single = ""
	}
	armed := (single != "" || double != "") && (owner.barrelTargetReady() || double == "quick" && a.pane != nil && (a.barrelTargetReady() || a.pane.barrelTargetReady())) && !a.settingsUI.over &&
		(a.pane == nil || !a.pane.settingsUI.over)
	tabletBarrelInbox.armed.Store(armed)
	b := &a.barrelUI
	page := owner.cv.Current()
	changed := b.owner != owner || b.doc != owner.doc || b.page != page || b.single != single || b.double != double
	if !armed || changed {
		b.recognizer = barrelRecognizer{}
		b.owner, b.doc, b.page, b.single, b.double = owner, owner.doc, page, single, double
	}
	overflow := tabletBarrelInbox.overflow.Swap(false)
	if overflow {
		b.recognizer = barrelRecognizer{}
	}
	apply := func(count int, e barrelEvent, first barrelEvent) {
		if count == 1 {
			owner.applyTabletBarrel(single)
		}
		if count == 2 {
			if double == "quick" {
				pt := e.pos.Sub(a.radial.inset)
				target := a.tabletRadialOwnerAt(pt)
				if target != nil && a.tabletRadialOwnerAt(first.pos.Sub(a.radial.inset)) == target &&
					abs(float32(first.pos.X-e.pos.X)) <= float32(gtx.Dp(100)) && abs(float32(first.pos.Y-e.pos.Y)) <= float32(gtx.Dp(100)) {
					a.tabletRadialStart(target, pt, gtx)
				}
			} else {
				owner.applyTabletBarrel(double)
			}
		}
	}
	for {
		select {
		case e := <-tabletBarrelInbox.events:
			if armed && !changed && !overflow && gtx.Now.Sub(e.at) <= time.Second {
				first := b.recognizer.single
				apply(b.recognizer.update(e, double != ""), e, first)
			}
		default:
			count, next := b.recognizer.expire(gtx.Now)
			if armed {
				apply(count, barrelEvent{}, barrelEvent{})
				if !next.IsZero() {
					gtx.Execute(op.InvalidateCmd{At: next})
				}
			}
			return
		}
	}
}

func (a *App) barrelTargetReady() bool {
	return !a.home && a.loading == "" && !a.homeUI.saving && !a.settingsUI.over &&
		!a.showMenu && !a.showPages && !a.showSetup && !a.cv.Editing() && !a.cv.ZoomWindowOn() &&
		!a.penDock.wheel.open && !a.pdfSticky.show && !a.linkUI.on && !a.exportUI.on &&
		!a.paletteUI.on && !a.tabletRenameOpen() && !a.tourUI.on && !a.featureGuide.open
}

func (a *App) applyTabletBarrel(action string) {
	if !a.barrelTargetReady() {
		return
	}
	switch action {
	case "eraser":
		b := &a.barrelUI
		if a.cv.Tool != canvas.Eraser {
			b.beforeEraser, b.hasBefore = a.cv.Tool, true
			a.cv.SetTool(canvas.Eraser)
		} else if b.hasBefore {
			a.cv.SetTool(b.beforeEraser)
			b.hasBefore = false
		} else {
			a.cv.SetTool(canvas.Pen)
		}
	case "undo":
		a.undo()
	default:
		return
	}
	a.redraw()
}
