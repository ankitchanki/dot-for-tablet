//go:build (android && dottablet) || tabletpreview

package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/ink"
	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

const (
	radialMain = iota
	radialNib
	radialPenControls
	radialHighlight
	radialEraser
	radialWidth
	radialColor
	radialPattern
	radialPresets
)

type tabletRadial struct {
	bounds           image.Rectangle // visible pane in the root content coordinate system
	inset            image.Point
	owner            *App
	doc              *document.Document
	page, menu, bank int
	anchor           image.Point
	started          time.Time
	size             image.Point
	dismiss, center  widget.Clickable
	main             [4]widget.Clickable
	options          [11]widget.Clickable
	picker           penDockWheel
}

type radialChoice struct {
	icon   glyph
	label  string
	swatch color.NRGBA
	active bool
	width  int
	do     func()
}

func (a *App) tabletRadialSetBounds(r image.Rectangle) { a.radial.bounds = r }
func (a *App) tabletRadialSetInset(p image.Point)      { a.radial.inset = p }
func (a *App) tabletRadialClearBounds() {
	a.radial.bounds = image.Rectangle{}
	if a.pane != nil {
		a.pane.radial.bounds = image.Rectangle{}
	}
}
func (a *App) tabletRadialOwnerAt(pos image.Point) *App {
	if a.pane != nil && pos.In(a.pane.radial.bounds) {
		return a.pane
	}
	if pos.In(a.radial.bounds) {
		return a
	}
	return nil
}
func (a *App) tabletRadialRoot() *App {
	if a.pageNotesParent != nil {
		return a.pageNotesParent
	}
	if a.backupParent != nil {
		return a.backupParent
	}
	return a
}
func (a *App) tabletRadialOpen() bool { return a.radial.owner != nil }
func (a *App) tabletRadialClose() {
	r := &a.radial
	r.owner, r.doc = nil, nil
	r.picker = penDockWheel{}
	diagnosticPenDockEvent("pendock.quick.close", false)
	a.redraw()
}
func (a *App) tabletRadialTyping(g C) bool {
	r := &a.tabletRadialRoot().radial
	return r.owner != nil && r.picker.picker != nil && g.Focused(&r.picker.picker.hex)
}
func (a *App) tabletRadialKey(g C, e key.Event) bool {
	root := a.tabletRadialRoot()
	if !root.tabletRadialOpen() {
		return false
	}
	if e.Name == key.NameEscape && e.State == key.Press {
		r := &root.radial
		if r.picker.picker != nil {
			r.picker = penDockWheel{}
			g.Execute(key.FocusCmd{})
		} else if r.menu != radialMain {
			r.menu, r.bank = radialMain, 0
		} else {
			root.tabletRadialClose()
		}
		return true
	}
	// The focused custom-color editor, not the notebook, gets keyboard input.
	return true
}
func (a *App) tabletRadialReady() bool {
	return a.barrelTargetReady() && a.doc != nil && len(a.doc.Pages) > 0 &&
		!a.cv.InputActive() && !a.showHelp && !a.findUI.on && !a.stickerUI.on &&
		!a.librarySwitch.opened && !a.penDock.guide && !a.readerLayersOpen() && !a.readerDisplayOpen()
}
func (a *App) tabletRadialStart(target *App, pt image.Point, g C) {
	if target == nil || !target.tabletRadialReady() {
		return
	}
	if a.radial.owner != nil {
		a.tabletRadialClose()
		return
	}
	r := &a.radial
	r.owner, r.doc, r.page, r.anchor = target, target.doc, target.cv.Current(), pt
	r.menu, r.bank = radialMain, 0
	r.started, r.size = g.Now, g.Constraints.Max
	target.showStyle = false
	target.penDock.writing.dismiss()
	diagnosticPenDockEvent("pendock.quick.open", false)
	a.redraw()
}
func tabletRadialPivot(anchor, sz image.Point, r int) image.Point {
	return image.Pt(min(max(anchor.X, r), sz.X-r), min(max(anchor.Y, r), sz.Y-r))
}
func radialAt(p image.Point, r float64, angle float64) image.Point {
	return p.Add(image.Pt(int(math.Round(r*math.Cos(angle))), int(math.Round(r*math.Sin(angle)))))
}
func radialOrbit(g C, p image.Point, inner, outer int, start, span float64, fill color.NRGBA) {
	if outer <= inner || inner < 1 || span <= 0 {
		return
	}
	var path clip.Path
	path.Begin(g.Ops)
	pt := func(r, a float64) { q := radialAt(p, r, a); path.LineTo(f32.Pt(float32(q.X), float32(q.Y))) }
	p0 := radialAt(p, float64(outer), start)
	path.MoveTo(f32.Pt(float32(p0.X), float32(p0.Y)))
	n := max(12, int(span*12))
	for i := 1; i <= n; i++ {
		pt(float64(outer), start+span*float64(i)/float64(n))
	}
	for i := n; i >= 0; i-- {
		pt(float64(inner), start+span*float64(i)/float64(n))
	}
	path.Close()
	paint.FillShape(g.Ops, fill, clip.Outline{Path: path.End()}.Op())
}
func radialScale(g C) float64 {
	sz := g.Constraints.Max
	return min(float64(g.Metric.PxPerDp), float64(min(sz.X, sz.Y))/276)
}
func (a *App) tabletRadialView(g C) {
	r := &a.radial
	if r.owner == nil {
		r.size = g.Constraints.Max
		return
	}
	p := r.owner
	if r.size != g.Constraints.Max || p.doc != r.doc || p.cv.Current() != r.page || p.radial.bounds.Empty() ||
		!p.tabletRadialReady() || p != a && p != a.pane || a.studyPlannerOpen() {
		a.tabletRadialClose()
		return
	}
	sc := radialScale(g)
	if sc < .68 {
		a.tabletRadialClose()
		return
	}
	px := func(v float64) int { return max(1, int(math.Round(v*sc))) }
	sz := g.Constraints.Max
	if r.dismiss.Clicked(g) {
		a.tabletRadialClose()
		g.Execute(op.InvalidateCmd{})
		return
	}
	r.dismiss.Layout(g, func(g C) D {
		semantic.DescriptionOp("Dismiss S Pen quick tools").Add(g.Ops)
		return D{Size: sz}
	})
	if r.picker.picker != nil {
		p.dockColorPicker(g, &r.picker)
		return
	}
	pivot := tabletRadialPivot(r.anchor, sz, px(133))
	if !motionOff && g.Now.Sub(r.started) < 135*time.Millisecond {
		f := float32(max(0.05, ease(float64(g.Now.Sub(r.started))/float64(135*time.Millisecond))))
		defer paint.PushOpacity(g.Ops, f).Pop()
		g.Execute(op.InvalidateCmd{})
	}
	ivory := refLight(0xfaf7f2, cSurface)
	line := refLight(0xe0d2c0, cardLineHi)
	shadow := refLight(0xe8dfd4, cShadow)
	paint.FillShape(g.Ops, shadow, clip.Ellipse(image.Rectangle{Min: pivot.Add(image.Pt(-px(72), -px(70))), Max: pivot.Add(image.Pt(px(72), px(74)))}).Op(g.Ops))
	for i := 0; i < 4; i++ {
		angle := -3*math.Pi/4 + float64(i)*math.Pi/2
		tint := ivory
		selected := i == 0 && p.cv.Tool == canvas.Pen || i == 1 && p.cv.Tool == canvas.Highlighter || i == 2 && p.cv.Tool == canvas.Eraser
		if selected {
			tint = [4]color.NRGBA{refLight(0xeaddf5, cSurface2), refLight(0xf9e5a2, cSurface2), refLight(0xe2e3d9, cSurface2), ivory}[i]
		}
		radialOrbit(g, pivot, px(21), px(70), angle-math.Pi/4+.026, math.Pi/2-.052, tint)
		place := radialAt(pivot, float64(px(46)), angle)
		ico, label := [4]glyph{gTabletPen, gTabletHighlight, gTabletEraser, gUndo}[i], [4]string{"Pen and nib", "Highlighter", "Eraser", "Undo"}[i]
		if radialButton(g, &r.main[i], place, px(43), radialChoice{icon: ico, label: label, active: selected}, false, ivory, line) {
			switch i {
			case 0:
				p.cv.SetTool(canvas.Pen)
				r.menu, r.bank = radialNib, 0
			case 1:
				p.cv.SetTool(canvas.Highlighter)
				r.menu, r.bank = radialHighlight, 0
			case 2:
				p.cv.SetTool(canvas.Eraser)
				r.menu, r.bank = radialEraser, 0
			case 3:
				if p.hist != nil && p.hist.CanUndo() {
					p.undo()
				}
				a.tabletRadialClose()
				return
			}
			g.Execute(op.InvalidateCmd{})
		}
	}
	centerLabel := "Close S Pen quick tools"
	centerGlyph := gClose
	if r.menu != radialMain {
		centerLabel = "Back to prior tool options"
		centerGlyph = refBack
	}
	if radialButton(g, &r.center, pivot, px(36), radialChoice{icon: centerGlyph, label: centerLabel}, true, ivory, line) {
		switch r.menu {
		case radialMain:
			a.tabletRadialClose()
		case radialWidth, radialColor, radialPattern, radialPresets:
			if p.cv.Tool == canvas.Highlighter {
				r.menu = radialHighlight
			} else {
				r.menu = radialPenControls
			}
		default:
			r.menu = radialMain
		}
		r.bank = 0
		g.Execute(op.InvalidateCmd{})
		return
	}
	choices := a.tabletRadialOptions(p, r)
	if len(choices) == 0 {
		return
	}
	// Arc opens away from the nearest writing edge, keeping options inside the screen.
	step := .49
	if len(choices) > 8 {
		step = .47
	}
	mid := -math.Pi / 2
	if r.anchor.X < sz.X/4 {
		mid = 0
	} else if r.anchor.X > sz.X*3/4 {
		mid = math.Pi
	} else if r.anchor.Y < sz.Y/3 {
		mid = math.Pi / 2
	}
	start := mid - float64(len(choices)-1)*step/2
	radialOrbit(g, pivot, px(82), px(127), start-.24, step*float64(len(choices)-1)+.48, shadow)
	for i, o := range choices {
		if radialButton(g, &r.options[i], radialAt(pivot, float64(px(104)), start+step*float64(i)), px(42), o, true, ivory, line) {
			o.do()
			g.Execute(op.InvalidateCmd{})
			break
		}
	}
}

func (a *App) tabletRadialOptions(p *App, r *tabletRadial) []radialChoice {
	cv := p.cv
	hi := cv.Tool == canvas.Highlighter
	w := penDockWheel{high: hi}
	choose := func(i int) func() { return func() { r.menu, r.bank = i, 0 } }
	option := func(icon glyph, label string, active bool, do func()) radialChoice {
		return radialChoice{icon: icon, label: label, active: active, do: do}
	}
	save := func() {
		if !hi && cv.Tool == canvas.Pen {
			p.dockRememberPen()
		}
		p.dockSaveWritingPreference("pendock.quick.preference")
	}
	out := []radialChoice{}
	add := func(i int, k glyph, s string) { out = append(out, option(k, s, false, choose(i))) }
	switch r.menu {
	case radialNib:
		for i, s := range ink.StyleNames {
			out = append(out, option(dockTipGlyph(ink.Style(i), cv.PenColor), s, int(cv.PenStyle) == i, func() {
				p.dockSelectPen(ink.Style(i))
				p.dockSaveWritingPreference("pendock.quick.nib")
				r.menu, r.bank = radialPenControls, 0
			}))
		}
	case radialPenControls, radialHighlight:
		if hi {
			add(radialPattern, wheelPatternGlyphs[0], "Highlighter pattern")
		} else {
			add(radialNib, gTabletPen, "Pen nib")
			add(radialPattern, wheelPatternGlyphs[0], "Stroke pattern")
		}
		add(radialWidth, dockWidthGlyph, "Width")
		add(radialColor, dockColorGlyph, "Color")
		add(radialPresets, gStar, "Saved presets")
	case radialEraser:
		out = append(out, option(gTabletEraser, "Erase whole strokes", cv.EraserMode == canvas.EraseStroke, func() { cv.EraserMode = canvas.EraseStroke; save() }))
		out = append(out, option(wheelPatternGlyphs[0], "Erase only what the tip touches", cv.EraserMode == canvas.ErasePartial, func() { cv.EraserMode = canvas.ErasePartial; save() }))
		for i, v := range []float32{6, 12, 20, 30} {
			out = append(out, radialChoice{label: fmt.Sprintf("Eraser radius %g", v), width: 5 + i*4, active: abs(cv.EraserRadius-v) < .1, do: func() { cv.EraserRadius = v; save() }})
		}
	case radialWidth:
		widths := w.widths()
		pg := 5
		start := min(r.bank*pg, (len(widths)-1)/pg*pg)
		if start > 0 {
			out = append(out, option(refBack, "Smaller sizes", false, func() { r.bank-- }))
		}
		for i, v := range widths[start:min(start+pg, len(widths))] {
			out = append(out, radialChoice{label: fmt.Sprintf("Width %g", v), width: 4 + i*3, active: abs(p.dockCurrentWidth(&w)-v) < .01, do: func() { p.dockSetWidth(&w, v); save() }})
		}
		if start+pg < len(widths) {
			out = append(out, option(refNext, "Larger sizes", false, func() { r.bank++ }))
		}
	case radialColor:
		var colors [96]dockWheelOption
		n := p.dockPalette(&w, &colors)
		const pg = 5
		start := r.bank * pg
		if start >= n {
			r.bank = 0
			start = 0
		}
		if start > 0 {
			out = append(out, option(refBack, "Previous colors", false, func() { r.bank-- }))
		}
		for _, o := range colors[start:min(start+pg, n)] {
			out = append(out, radialChoice{swatch: o.swatch, label: o.label, active: o.active, do: func() { p.applyToolColor(o.swatch, true); save() }})
		}
		if start+pg < n {
			out = append(out, option(refNext, "More colors", false, func() { r.bank++ }))
		}
		pinned := false
		for _, v := range p.cfg.PenDockColorPins {
			if v == dockColorKey(p.dockCurrentColor(&w)) {
				pinned = true
				break
			}
		}
		out = append(out, option(gStar, "Star or unstar current color", pinned, func() { p.dockToggleStar(&w); save() }))
		out = append(out, option(gDropper, "Custom color picker", false, func() {
			r.picker = penDockWheel{high: hi, picker: newColorPicker()}
			r.picker.picker.Sync(p.dockCurrentColor(&w))
		}))
	case radialPattern:
		patterns := wheelPenPatterns[:]
		if hi {
			patterns = wheelPatterns[:]
		}
		for i, s := range patterns {
			on := cv.SnapShapes == (i == 1)
			if hi {
				on = (i == 2 && cv.HighlightSnap) || !cv.HighlightSnap && ((i == 1) == cv.SnapHoldEnabled()) && i < 2
			}
			out = append(out, option(wheelPatternGlyphs[i], s, on, func() {
				if hi {
					cv.HighlightSnap = i == 2
					cv.HighlightHoldMode = 1
					if i == 1 {
						cv.HighlightHoldMode = 2
					}
				} else {
					cv.SnapShapes = i == 1
				}
				save()
			}))
		}
	case radialPresets:
		for i := 0; i < min(len(p.cfg.PenFavs), 7); i++ {
			f := p.cfg.PenFavs[i]
			c := color.NRGBA{R: f.Color[0], G: f.Color[1], B: f.Color[2], A: 255}
			out = append(out, radialChoice{label: fmt.Sprintf("Writing preset %d", i+1), swatch: c, do: func() { p.useFav(i); a.tabletRadialClose() }})
		}
		if len(p.cfg.PenFavs) < maxFavs {
			out = append(out, option(gAdd, "Save current writing preset", false, func() {
				w.tab = dockWheelPresets
				p.dockChoose(&w, w.detailsLayer(), dockSavePreset, &w.swatches, 0)
			}))
		}
	}
	return out
}

var refNext = iconGlyph(icons.NavigationChevronRight)

func radialButton(g C, c *widget.Clickable, p image.Point, d int, o radialChoice, filled bool, base, line color.NRGBA) bool {
	defer offset(g, p.X-d/2, p.Y-d/2).Pop()
	size := image.Pt(d, d)
	g.Constraints = layout.Exact(size)
	clicked := c.Clicked(g)
	c.Layout(g, func(g C) D {
		semantic.Button.Add(g.Ops)
		semantic.DescriptionOp(o.label).Add(g.Ops)
		semantic.SelectedOp(o.active).Add(g.Ops)
		bg, edge := color.NRGBA{}, color.NRGBA{}
		if filled {
			bg, edge = base, line
		}
		if c.Pressed() || c.Hovered() || (o.active && filled) {
			bg = refLight(0xebe0f4, cSurface2)
			edge = cAccent
		}
		refRect(g, image.Rectangle{Max: size}, d/2, bg, edge)
		if o.swatch.A != 0 || o.width > 0 {
			pen := o.swatch
			w := d/2 + 1
			if o.width > 0 {
				w = min(d/2, max(4, g.Dp(unit.Dp(o.width))))
				pen = cText
			}
			inset := (d - w) / 2
			refRect(g, image.Rect(inset, inset, inset+w, inset+w), w/2, pen, line)
		} else if o.icon != nil {
			w := min(g.Dp(25), d*3/5)
			z := (d - w) / 2
			off := offset(g, z, z)
			o.icon(g, w, cText)
			off.Pop()
		}
		return D{Size: size}
	})
	return clicked
}
