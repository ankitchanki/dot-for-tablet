package ui

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type splitTabsState struct {
	left, right widget.Clickable
	swipe       splitTabSwipe
}

type splitTabSwipe struct {
	touches         map[pointer.ID]struct{}
	id              pointer.ID
	start           f32.Point
	rejected, moved bool
}

// The swipe hit area is a passive sibling of the buttons, limited to the
// tab strip. Do not register a document gesture: even at fit, the page may
// be starting a scroll or pinch, and the gesture must not own those touches.
func (s *splitTabSwipe) update(gtx C, enabled bool) (delta int, suppressTap bool) {
	if !enabled {
		clear(s.touches)
		return 0, false
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if e.Kind == pointer.Cancel {
			clear(s.touches)
			continue
		}
		// Android reports stylus and eraser as mouse; neither may swipe.
		if e.Source != pointer.Touch {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if len(s.touches) == 0 {
				s.id, s.start = e.PointerID, e.Position
				s.moved = false
				// The tab strip starts 8dp in from the window. Leave
				// the first 24dp to the Android navigation gesture.
				s.rejected = e.Position.X < float32(gtx.Dp(16))
			} else {
				s.rejected, s.moved = true, true
			}
			if s.touches == nil {
				s.touches = make(map[pointer.ID]struct{}, 2)
			}
			s.touches[e.PointerID] = struct{}{}
		case pointer.Drag, pointer.Release:
			if _, tracked := s.touches[e.PointerID]; !tracked {
				continue
			}
			if e.PointerID == s.id {
				dx := e.Position.X - s.start.X
				x := float32(math.Abs(float64(dx)))
				y := float32(math.Abs(float64(e.Position.Y - s.start.Y)))
				s.moved = s.moved || x >= float32(gtx.Dp(14)) || y >= float32(gtx.Dp(14))
				s.rejected = s.rejected || (y >= float32(gtx.Dp(14)) && y > x)
				if e.Kind == pointer.Release && !s.rejected && x >= float32(gtx.Dp(44)) && x >= 1.6*y {
					delta = 1
					if dx > 0 {
						delta = -1
					}
				}
			}
			if e.Kind == pointer.Release {
				suppressTap = suppressTap || s.moved
				delete(s.touches, e.PointerID)
			}
		}
	}
	return delta, suppressTap
}

func splitWide(gtx C) bool { return gtx.Constraints.Max.X >= gtx.Dp(765) }

func splitTabsHeight(gtx C) int {
	h := gtx.Dp(48)
	if gtx.Constraints.Max.Y <= h {
		return 0
	}
	return h
}

// Workspaces share the same tab row, keyboard and body-press selection.
func (a *App) updateSplitPaneFromTouches(gtx C) {
	for _, side := range []*int{leftSide, rightSide} {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: side, Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok {
				a.noteSplitPointer(e, side == rightSide)
			}
		}
	}
}

func (a *App) selectSplitTab(gtx C, right, wide, study bool) bool {
	wasRight := a.paneActive
	if wasRight == right {
		return true
	}
	if wasRight && study && !wide && !a.flushPageNotes() {
		return false
	}
	if !a.selectSplitDockTab(right) {
		return false
	}
	a.clearPDFStickyHover()
	if a.pane != nil {
		a.pane.clearPDFStickyHover()
	}
	if wasRight {
		a.pane.cv.FinishText()
	} else {
		a.cv.FinishText()
	}
	gtx.Execute(key.FocusCmd{})
	return true
}

func (a *App) updateSplitTabs(gtx C, wide, study bool) {
	s := &a.splitTabs
	delta, suppressTap := s.swipe.update(gtx, touchUI && splitTabsHeight(gtx) > 0)
	left, right := s.left.Clicked(gtx), s.right.Clicked(gtx)
	if delta != 0 {
		a.selectSplitTab(gtx, delta > 0, wide, study)
		return
	}
	if suppressTap {
		return
	}
	if left {
		a.selectSplitTab(gtx, false, wide, study)
	}
	if right {
		a.selectSplitTab(gtx, true, wide, study)
	}
}

func (a *App) splitPaneTitle() string {
	if a.home {
		return "Library"
	}
	path := a.path
	if a.doc != nil && len(a.doc.Pages) > 0 && a.doc.Pages[a.cv.Current()].Background.Type == "pdf" {
		return a.splitPDFTitle()
	}
	if path == "" {
		return "Untitled notebook"
	}
	return filepath.Base(path)
}

// Staged PDF paths can contain cache prefixes or disambiguators. The user
// already sees this notebook's name in Recents and in the reader.
func (a *App) splitPDFTitle() string {
	if a.path == "" {
		return "PDF"
	}
	return a.baseName() + ".pdf"
}

func (a *App) splitTabsHeader(gtx C, head int, study bool) {
	if head == 0 {
		return
	}
	p := a.pane
	left, right := a.splitPaneTitle(), p.splitPaneTitle()
	if study {
		// The tab names the bound reading session and page, not the current scroll.
		left, right = a.splitPDFTitle(), p.baseName()
	}
	r := image.Rect(0, 0, gtx.Constraints.Max.X, head)
	paint.FillShape(gtx.Ops, cSurface, clip.Rect(r).Op())
	block(gtx, r, 0)
	gtx.Constraints = layout.Exact(r.Size())
	layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(g C) D {
		action := func(btn *widget.Clickable, icon glyph, desc string, on bool) layout.Widget {
			return func(g C) D {
				if study {
					return studyRowIcon(g, btn, icon, desc, on)
				}
				w := g.Dp(36)
				defer clip.Rect{Max: image.Pt(w, w)}.Push(g.Ops).Pop()
				semantic.DescriptionOp(desc).Add(g.Ops)
				return a.iconBtnFeedback(g, btn, icon, on, desc, false)
			}
		}
		first, second := &a.closeSide, &p.closeSide
		firstIcon, firstLabel, secondLabel, on := gClose, "Close left pane", "Close right pane", false
		if study {
			first, second = &a.pageNotes.paper, &a.pageNotes.close
			firstIcon, firstLabel, secondLabel, on = gPageNotePaper, "Note paper and ruling", "Close page notes", p.showSetup
		}
		children := []layout.FlexChild{
			layout.Flexed(1, func(g C) D {
				w, gap := g.Constraints.Max.X, g.Dp(4)
				if study {
					gap = 0
				}
				rightMax := max(0, min(g.Dp(210), (w-gap)/2))
				// Measure the short tab first so the filename gets the spare
				// space but the tabs still sit directly beside each other.
				mask := g
				mask.Constraints.Min = image.Point{}
				mask.Constraints.Max.X = rightMax
				d := recordWidget(mask, func(g C) D { return a.splitTab(g, &a.splitTabs.right, right, a.paneActive, study) })
				mask.Constraints.Max.X = max(0, min(g.Dp(310), w-d.dims.Size.X-gap))
				l := a.splitTab(mask, &a.splitTabs.left, left, !a.paneActive, study)
				t := op.Offset(image.Pt(l.Size.X+gap, 0)).Push(g.Ops)
				d.call.Add(g.Ops)
				t.Pop()
				h := max(l.Size.Y, d.dims.Size.Y)
				if touchUI && w > 0 && h > 0 {
					// Keep paper/close controls and the canvases outside the swipe area.
					area := clip.Rect{Max: image.Pt(w, h)}.Push(g.Ops)
					pass := pointer.PassOp{}.Push(g.Ops)
					event.Op(g.Ops, &a.splitTabs.swipe)
					pass.Pop()
					area.Pop()
				}
				return D{Size: image.Pt(w, h)}
			}),
		}
		if study {
			s := &a.pageNotes
			reader := a.studyReaderTarget()
			back := func(g C) D {
				return a.tabletLibraryBack(g, &s.readerBack, iconGlyph(icons.NavigationArrowBack), false, true, func() {
					a.pane.drainCloseDraft(g)
					a.goHome()
				})
			}
			children = append([]layout.FlexChild{layout.Rigid(back)}, children...)
			wide := splitWide(gtx)
			children = append(children, layout.Rigid(action(&s.readerPages, gPages, "Pages", reader.showPages)),
				layout.Rigid(action(&s.readerMore, iconGlyph(icons.NavigationMoreHoriz), "More reader actions", reader.showMenu)))
			pageWidth := 0
			if g.Constraints.Max.X >= g.Dp(365) {
				pageWidth = g.Dp(61)
				children = append(children, layout.Rigid(func(g C) D {
					g.Constraints.Min.X, g.Constraints.Max.X = pageWidth, pageWidth
					label := fmt.Sprintf("Page %d", s.page)
					semantic.DescriptionOp(label).Add(g.Ops)
					return layout.Center.Layout(g, func(g C) D { return a.text(g, label, cMuted, 12) })
				}))
			}
			if wide {
				label := "Show writable PDF margin"
				if s.margin.Enabled {
					label = "Return to equal-width page notes"
				}
				children = append(children, layout.Rigid(action(&s.marginButton, gSplit, label, s.margin.Enabled)))
			}
			// Measure from the fixed controls on the right: Pages, More,
			// optional margin, paper, close. The popup uses window coordinates.
			w, h, right := g.Dp(44), r.Dy(), r.Max.X-g.Dp(8)
			after := 3
			if wide {
				after++
			}
			s.readerAnchor = image.Rect(right-(after+1)*w-pageWidth, 0, right-after*w-pageWidth, h)
			s.readerMoreAnchor = s.readerAnchor.Add(image.Pt(w, 0))
		}
		children = append(children, layout.Rigid(action(first, firstIcon, firstLabel, on)),
			layout.Rigid(action(second, gClose, secondLabel, false)))
		return layout.Flex{Alignment: layout.Middle}.Layout(g, children...)
	})
}

func (a *App) splitTab(gtx C, btn *widget.Clickable, title string, active, study bool) D {
	if gtx.Constraints.Max.X <= 0 {
		return D{}
	}
	gtx.Constraints.Min = image.Point{}
	// Use the full name for accessibility, visually ellipsize long names.
	visual := strings.TrimSpace(title)
	if visual == "" {
		visual = "Untitled"
	}
	pad, h := min(gtx.Dp(10), gtx.Constraints.Max.X/4), gtx.Dp(40)
	words := gtx
	words.Constraints.Max.X -= 2 * pad
	d := recordWidget(words, func(g C) D {
		l := material.Body2(a.th, visual)
		l.TextSize, l.Font.Weight, l.MaxLines = 13, font.SemiBold, 1
		l.Color = cText
		if !active {
			l.Color = cMuted
		}
		return l.Layout(g)
	})
	return btn.Layout(gtx, func(g C) D {
		semantic.DescriptionOp(title).Add(g.Ops)
		semantic.SelectedOp(active).Add(g.Ops)
		semantic.ClassOp(semantic.Button).Add(g.Ops)
		w := min(gtx.Constraints.Max.X, max(gtx.Dp(44), d.dims.Size.X+2*pad))
		box := image.Rect(0, 0, w, h)
		if study {
			corner := g.Dp(8)
			bg, outline := cSurface2, cBorder
			if active {
				bg, outline = blend(cSurface2, cAccent, .18), blend(cBorder, cAccent, .5)
			}
			if btn.Pressed() {
				bg = blend(bg, cAccent, .18)
			}
			tab := clip.RRect{Rect: box, NW: corner, NE: corner}
			paint.FillShape(g.Ops, outline, tab.Op(g.Ops))
			tab.Rect = image.Rect(1, 1, max(1, w-1), h)
			if tab.Rect.Dx() > 0 {
				paint.FillShape(g.Ops, bg, tab.Op(g.Ops))
			}
		} else if active || btn.Pressed() {
			bg := cSurface2
			if active {
				bg = blend(cSurface2, cAccent, .16)
			}
			paint.FillShape(g.Ops, bg, clip.UniformRRect(box.Inset(g.Dp(2)), g.Dp(7)).Op(g.Ops))
		}
		if active && w >= g.Dp(18) {
			paint.FillShape(g.Ops, cAccent, clip.Rect(image.Rect(g.Dp(8), h-g.Dp(5), w-g.Dp(8), h-g.Dp(3))).Op())
		}
		defer op.Offset(image.Pt((w-d.dims.Size.X)/2, (h-d.dims.Size.Y)/2)).Push(g.Ops).Pop()
		d.call.Add(g.Ops)
		return D{Size: box.Size()}
	})
}

func studyRowIcon(gtx C, btn *widget.Clickable, icon glyph, label string, selected bool) D {
	w := min(gtx.Dp(44), gtx.Constraints.Max.X)
	h := min(gtx.Dp(44), gtx.Constraints.Max.Y)
	if w <= 0 || h <= 0 {
		return D{}
	}
	return btn.Layout(gtx, func(g C) D {
		semantic.DescriptionOp(label).Add(g.Ops)
		semantic.Button.Add(g.Ops)
		semantic.SelectedOp(selected).Add(g.Ops)
		r := image.Rect(0, 0, w, h)
		ink := cMuted
		if selected || btn.Hovered() || btn.Pressed() {
			ink = cAccent
			paint.FillShape(g.Ops, cSurface2, clip.UniformRRect(r.Inset(g.Dp(5)), g.Dp(7)).Op(g.Ops))
		}
		side := g.Dp(17)
		defer op.Offset(r.Size().Sub(image.Pt(side, side)).Div(2)).Push(g.Ops).Pop()
		icon(g, side, ink)
		return D{Size: r.Size()}
	})
}
