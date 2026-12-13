package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/export"
)

const readerShareEntrance = 145 * time.Millisecond

type readerSharePopoverState struct {
	anchor, panel            image.Rectangle
	entered                  time.Time
	close, outside, advanced widget.Clickable
	list                     widget.List
	more                     bool
}

// Place the share panel near the right edge. If Share is the leftmost control
// of a long toolbar, keep the panel just under it instead of detaching it
// from the anchor. Narrow panes keep margins and scroll independently.
func readerSharePanelRect(g C, anchor image.Rectangle, more, rangeMode bool) image.Rectangle {
	window := g.Constraints.Max
	edge, gap := g.Dp(10), g.Dp(8)
	width := min(g.Dp(344), window.X-2*edge)
	if width < g.Dp(145) || window.Y-2*edge < g.Dp(90) {
		return image.Rectangle{}
	}
	height := g.Dp(210)
	if rangeMode {
		height += g.Dp(54)
	}
	if more {
		height += g.Dp(148)
	}
	y := anchor.Max.Y + gap
	if anchor.Empty() {
		y = g.Dp(54)
	}
	// Allow expansion above the toolbar in short resized views. The page
	// remains visible and the list can scroll behind the fixed buttons.
	if window.Y-y-edge < g.Dp(94) {
		y = edge
	}
	height = min(height, window.Y-y-edge)
	x := window.X - width - edge
	if !anchor.Empty() {
		center := (anchor.Min.X + anchor.Max.X) / 2
		x = clampShare(center-g.Dp(22), edge, x)
	}
	return image.Rect(x, y, x+width, y+height)
}

func clampShare(n, lo, hi int) int { return max(lo, min(n, hi)) }

func readerShareEntranceFrame(now, started time.Time, disable bool) (float32, float32) {
	if disable || !now.Before(started.Add(readerShareEntrance)) {
		return 1, 0
	}
	t := float32(ease(float64(now.Sub(started)) / float64(readerShareEntrance)))
	return t, 1 - t
}

func (a *App) readerSharePopover(g C, pages []int, problem string) {
	s := &a.exportUI
	p := &s.sharePopover
	if p.close.Clicked(g) || p.outside.Clicked(g) {
		if !s.picking {
			g.Execute(key.FocusCmd{})
			a.cancelExport()
			g.Execute(op.InvalidateCmd{})
			return
		}
	}
	if p.advanced.Clicked(g) {
		p.more = !p.more
		p.list.Position = layout.Position{}
	}
	r := readerSharePanelRect(g, p.anchor, p.more, s.mode == exportRange)
	p.panel = r
	if p.entered.IsZero() {
		p.entered = g.Now
	}

	if r.Empty() {
		if !s.picking {
			g.Execute(key.FocusCmd{})
			a.cancelExport()
		}
		return
	}
	// No scrim: the current page/position remain visible. A tap outside
	// dismisses the panel without also drawing or activating reader chrome.
	p.outside.Layout(g, func(g C) D { return D{Size: g.Constraints.Max} })
	aOpacity, slide := readerShareEntranceFrame(g.Now, p.entered, motionOff)
	if slide > 0 {
		g.Execute(op.InvalidateCmd{})
		opacity := paint.PushOpacity(g.Ops, aOpacity)
		defer opacity.Pop()
	}
	animationY := -int(float32(g.Dp(5)) * slide)
	r = r.Add(image.Pt(0, animationY))
	defer op.Offset(r.Min).Push(g.Ops).Pop()
	box := image.Rectangle{Max: r.Size()}
	radius := g.Dp(16)
	// Tiny anchor pointer to clarify that this is the app's Share panel.
	if !p.anchor.Empty() && r.Min.Y > p.anchor.Max.Y {
		x := clampShare((p.anchor.Min.X+p.anchor.Max.X)/2-r.Min.X, radius, r.Dx()-radius)
		var corner clip.Path
		corner.Begin(g.Ops)
		corner.MoveTo(f32.Pt(float32(x-g.Dp(7)), 1))
		corner.LineTo(f32.Pt(float32(x), -float32(g.Dp(6))))
		corner.LineTo(f32.Pt(float32(x+g.Dp(7)), 1))
		corner.Close()
		paint.FillShape(g.Ops, cSurface, clip.Outline{Path: corner.End()}.Op())
	}
	surface(g, box, radius)
	defer clip.UniformRRect(box, radius).Push(g.Ops).Pop()
	g.Constraints = layout.Exact(r.Size())
	layout.Inset{Left: 12, Right: 12, Top: 7, Bottom: 8}.Layout(g, func(g C) D {
		header := layout.Rigid(func(g C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(g,
				layout.Flexed(1, func(g C) D {
					label := material.Body1(a.th, "Share as PDF")
					label.Color, label.MaxLines, label.TextSize = cText, 1, unit.Sp(17)
					return label.Layout(g)
				}),
				layout.Rigid(func(g C) D { return a.iconBtnFeedback(g, &p.close, gClose, false, "Close Share options", false) }))
		})
		footer := layout.Rigid(func(g C) D {
			return layout.Inset{Top: 5}.Layout(g, func(g C) D {
				return layout.Flex{Spacing: layout.SpaceStart}.Layout(g,
					layout.Rigid(func(g C) D { return a.chip(g, &s.cancel, "Cancel", false) }),
					layout.Rigid(func(g C) D {
						label := "Share…"
						switch {
						case s.picking || s.pending != nil:
							label = "Preparing…"
						case s.key == a.exportKey(pages) && s.err != nil:
							label = "Retry share…"
						}
						return a.chip(g, &s.save, label, pages != nil && !s.picking && s.pending == nil)
					}))
			})
		})
		body := layout.Flexed(1, func(g C) D {
			p.list.Axis = layout.Vertical
			ws := a.readerShareRows(pages, problem)
			return material.List(a.th, &p.list).Layout(g, len(ws), func(g C, i int) D { return ws[i](g) })
		})
		return layout.Flex{Axis: layout.Vertical}.Layout(g, header, body, footer)
	})
}

func (a *App) readerShareRows(pages []int, problem string) []layout.Widget {
	s := &a.exportUI
	p := &s.sharePopover
	n := len(a.doc.Pages)
	ws := []layout.Widget{
		func(g C) D { return a.text(g, "Choose what to share", cMuted, 12) },
		func(g C) D {
			return flow(g,
				func(g C) D { return a.chip(g, &s.modes[exportCurrent], "Current page", s.mode == exportCurrent) },
				func(g C) D { return a.chip(g, &s.modes[exportAll], fmt.Sprintf("All (%d)", n), s.mode == exportAll) },
				func(g C) D { return a.chip(g, &s.modes[exportRange], "Range", s.mode == exportRange) })
		},
	}
	if s.mode == exportRange {
		ws = append(ws, func(g C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(g,
				layout.Flexed(1, func(g C) D { semantic.DescriptionOp("First page").Add(g.Ops); return a.field(g, &s.from, "From") }),
				layout.Rigid(func(g C) D {
					return layout.Inset{Left: 8, Right: 8}.Layout(g, func(g C) D { return a.text(g, "to", cMuted, 13) })
				}),
				layout.Flexed(1, func(g C) D { semantic.DescriptionOp("Last page").Add(g.Ops); return a.field(g, &s.to, "To") }))
		})
	}
	ws = append(ws, func(g C) D {
		return layout.Inset{Top: 4, Bottom: 3}.Layout(g, func(g C) D {
			label := problem
			ink := cDanger
			if pages != nil {
				label = a.pagesSummary(pages) + " · Preparing PDF…"
				ink = cMuted
				if s.key == a.exportKey(pages) {
					switch {
					case s.err != nil:
						label, ink = "Can't prepare the PDF", cDanger
					case s.data != nil:
						label = a.pagesSummary(pages) + " · " + humanSize(len(s.data))
					}
				}
			}
			return a.text(g, label, ink, 12)
		})
	}, func(g C) D {
		caption := "More PDF options"
		if p.more {
			caption = "Fewer PDF options"
		}
		return a.chip(g, &p.advanced, caption, p.more)
	})
	if p.more {
		for _, pair := range []struct {
			b     *widget.Bool
			label string
		}{
			{&s.ruling, "Page lines, grid & dots"}, {&s.print, "Print-friendly"}, {&s.blank, "Skip blank pages"},
			{&s.numbers, "Page numbers"}, {&s.date, "Today's date"},
		} {
			ws = append(ws, func(g C) D { return a.toggle(g, pair.b, pair.label) })
		}
		ws = append(ws,
			func(g C) D {
				return layout.Inset{Top: 4, Bottom: 4}.Layout(g, func(g C) D {
					semantic.DescriptionOp("Optional PDF header").Add(g.Ops)
					return a.field(g, &s.header, "Optional PDF header")
				})
			},
			func(g C) D { return a.title(g, "QUALITY") },
			func(g C) D {
				var choices []layout.Widget
				for i, name := range strings.Fields("Original Balanced Small") {
					choices = append(choices, func(g C) D { return a.chip(g, &s.qualities[i], name, s.quality == export.Quality(i)) })
				}
				return flow(g, choices...)
			})
	}
	return ws
}
