//go:build android || tabletpreview

package ui

import (
	"dot/internal/canvas"
	"dot/internal/ink"
	"dot/internal/settings"
	"fmt"
	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
	"image"
	"image/color"
	"slices"
)

var (
	wheelPatterns        = [...]string{"Freehand", "Hold straight", "Text snap"}
	wheelPatternGlyphs   = [...]glyph{iconGlyph(icons.EditorShowChart), iconGlyph(icons.ContentRemove), iconGlyph(icons.EditorFormatAlignLeft)}
	wheelPenWidths       = [...]float32{.4, .6, .8, 1, 1.2, 1.4, 1.7, 2, 2.5, 3, 3.5, 4.5, 5, 6, 7, 8, 10, 12}
	wheelHighlightWidths = [...]float32{3, 4, 5, 6, 7, 8.5, 10, 11, 12, 14, 16, 18, 21, 24}
	dockWidthGlyph       = iconGlyph(icons.ActionLineWeight)
	dockColorGlyph       = iconGlyph(icons.ImagePalette)
	dockStarredGlyph     = iconGlyph(icons.ToggleStar)
)

type dockWheelOption struct {
	label   string
	icon    glyph
	swatch  color.NRGBA
	number  string
	active  bool
	starred bool
}

func dockColorKey(c color.NRGBA) [4]uint8 { return [4]uint8{c.R, c.G, c.B, 255} }
func dockNRGBA(c [4]uint8) color.NRGBA    { return color.NRGBA{R: c[0], G: c[1], B: c[2], A: 255} }

func (a *App) dockCurrentColor(w *penDockWheel) color.NRGBA {
	if w.high {
		return a.cv.HighlighterColor
	}
	return a.cv.PenColor
}

// The first segment is pinned before ordinary recent colors. Duplicates
// are suppressed by matching RGB, regardless of tool opacity.
func (a *App) dockPalette(w *penDockWheel, out *[96]dockWheelOption) int {
	n := 0
	add := func(c color.NRGBA, name string, star bool) {
		c.A = 255
		for i := range n {
			if out[i].swatch == c {
				return
			}
		}
		if n == len(out) {
			return
		}
		if name == "" {
			name = fmt.Sprintf("Color #%02X%02X%02X", c.R, c.G, c.B)
		}
		out[n] = dockWheelOption{label: name, swatch: c, active: dockColorKey(c) == dockColorKey(a.dockCurrentColor(w)), starred: star}
		n++
	}
	for _, c := range a.cfg.PenDockColorPins {
		add(dockNRGBA(c), "", true)
	}
	for _, c := range a.recentColors {
		add(c, "", false)
	}
	if w.high {
		for _, c := range hiPalette {
			add(c, "", false)
		}
	}
	for _, c := range penPalette {
		add(c, "", false)
	}
	// Additional readable colors in both a pale and deeper swatch per hue.
	for _, c := range [...]uint32{0xfca5a5, 0xfdba74, 0xfde68a, 0xd9f99d, 0x86efac, 0x99f6e4, 0xa5f3fc, 0x93c5fd, 0xa5b4fc, 0xc4b5fd, 0xf0abfc, 0xf9a8d4,
		0x991b1b, 0x9a3412, 0xa16207, 0x4d7c0f, 0x166534, 0x115e59, 0x155e75, 0x1e40af, 0x3730a3, 0x6b21a8, 0x86198f, 0x9d174d,
		0x19121c, 0x3d3541, 0x5c505f, 0xaaa3ac, 0xe4dde5, 0xf6efe7} {
		add(color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255}, "", false)
	}
	return n
}

func (a *App) dockToggleStar(w *penDockWheel) {
	c := dockColorKey(a.dockCurrentColor(w))
	pins := slices.Clone(a.cfg.PenDockColorPins)
	if i := slices.Index(pins, c); i >= 0 {
		pins = slices.Delete(pins, i, i+1)
	} else {
		if len(pins) >= 16 {
			a.notify("Unpin a color before pinning another (16 maximum).")
			return
		}
		pins = append([][4]uint8{c}, pins...)
	}
	for _, other := range []*App{a, a.pane, a.pageNotesParent} {
		if other != nil {
			other.cfg.PenDockColorPins = pins
		}
	}
}

func (w *penDockWheel) widths() []float32 {
	if w.high {
		return wheelHighlightWidths[:]
	}
	return wheelPenWidths[:]
}

func (a *App) dockCurrentWidth(w *penDockWheel) float32 {
	if w.high {
		return a.cv.HighlighterWidth
	}
	return a.cv.PenWidth
}

func dockStepWidth(widths []float32, v float32, step int) float32 {
	if step < 0 {
		for i := len(widths) - 1; i >= 0; i-- {
			if widths[i] < v-.01 {
				return widths[i]
			}
		}
		return v
	}
	for _, x := range widths {
		if x > v+.01 {
			return x
		}
	}
	return v
}

func (a *App) dockSetWidth(w *penDockWheel, v float32) {
	if w.high {
		a.cv.HighlighterWidth = v
	} else {
		a.cv.PenWidth = v
	}
}

func (a *App) dockCenteredWidth(w *penDockWheel) float64 {
	i := 0
	v := a.dockCurrentWidth(w)
	for j, width := range w.widths() {
		if abs(width-v) < abs(w.widths()[i]-v) {
			i = j
		}
	}
	return float64(i)
}

func (a *App) dockChoose(w *penDockWheel, layer, choice int, swatches *[96]dockWheelOption, colors int) {
	if layer == 0 {
		if choice == dockWheelClose {
			w.open = false
			diagnosticPenDockEvent("pendock.wheel.close", false)
		} else if w.tab == choice {
			w.tab = dockWheelNone
		} else {
			w.tab = choice
			diagnosticPenDockEvent([...]string{"pendock.module.nib", "pendock.module.width", "pendock.module.color", "pendock.module.presets"}[choice], false)
			w.arcs[1] = dockArcInput{}
			switch choice {
			case dockWheelColor:
				w.colorCount = 0
			case dockWheelSize:
				w.arcs[1].offset = a.dockCenteredWidth(w)
			case dockWheelNib:
				if w.high {
					if a.cv.HighlightSnap {
						w.arcs[1].offset = 2
					} else if a.cv.SnapHoldEnabled() {
						w.arcs[1].offset = 1
					}
				} else {
					w.arcs[1].offset = float64(a.cv.PenStyle)
				}
			}
		}
		return
	}
	if w.tab == dockWheelNone {
		return
	}
	cv := a.cv
	kind := ""
	switch w.tab {
	case dockWheelNib:
		kind = "pendock.select.nib"
		if w.high && choice >= 0 && choice < len(wheelPatterns) {
			cv.HighlightSnap = choice == 2
			cv.HighlightHoldMode = 1
			if choice == 1 {
				cv.HighlightHoldMode = 2
			}
		} else if !w.high && choice >= 0 && choice < len(ink.StyleNames) {
			cv.PenStyle = ink.Style(choice)
		}
	case dockWheelSize:
		kind = "pendock.select.width"
		switch choice {
		case dockWidthDown, dockWidthUp:
			step := 1
			if choice == dockWidthDown {
				step = -1
			}
			a.dockSetWidth(w, dockStepWidth(w.widths(), a.dockCurrentWidth(w), step))
			w.arcs[1].offset = a.dockCenteredWidth(w)
		default:
			if choice >= 0 && choice < len(w.widths()) {
				a.dockSetWidth(w, w.widths()[choice])
			}
		}
	case dockWheelColor:
		kind = "pendock.select.color"
		if choice == dockStarColor {
			kind = "pendock.pin.color"
			a.dockToggleStar(w)
			w.arcs[1].offset = 0
			w.colorCount = 0
		} else if choice >= 0 && choice < colors {
			a.applyToolColor(swatches[choice].swatch, true)
			// The selected swatch becomes Recent #1 on the next frame.
			// Keep it in view rather than making the same tap jump to
			// a different color when the recent sub-list reorders.
			i := slices.Index(a.cfg.PenDockColorPins, dockColorKey(swatches[choice].swatch))
			if i < 0 {
				i = len(a.cfg.PenDockColorPins)
			}
			w.arcs[1].offset = float64(i)
			w.colorCount = 0
		}
	case dockWheelPresets:
		kind = "pendock.select.preset"
		if choice == dockSavePreset && len(a.cfg.PenFavs) < maxFavs {
			kind = "pendock.save.preset"
			a.cfg.PenFavs = append(slices.Clone(a.cfg.PenFavs), a.currentFav())
			for _, other := range []*App{a.pane, a.pageNotesParent} {
				if other != nil {
					other.cfg.PenFavs = a.cfg.PenFavs
				}
			}
		} else if choice >= 0 && choice < len(a.cfg.PenFavs) {
			a.useFav(choice)
			if w.high != (a.cv.Tool == canvas.Highlighter) {
				w.open = false
			}
		}
	}
	err := settings.Save(a.collectSettings())
	diagnosticPenDockEvent(kind, err != nil)
	if err != nil {
		a.notify("Couldn't save writing preference.")
	}
}

func dockTipGlyph(style ink.Style, inkColor color.NRGBA) glyph {
	switch style {
	case ink.Fountain, ink.Ballpoint, ink.Brush:
		return func(g C, size int, fg color.NRGBA) { drawDockWritingGlyph(g, size, fg, inkColor, style, false) }
	default:
		return func(g C, size int, fg color.NRGBA) { drawTip(g, style, size, fg) }
	}
}

func dockHighlighterGlyph(inkColor color.NRGBA) glyph {
	return func(g C, size int, fg color.NRGBA) { drawDockWritingGlyph(g, size, fg, inkColor, ink.Marker, true) }
}

// Draw a physical tip instead of a tilted action symbol. The broad contours
// carry each tool's identity even at 14dp or in an active high-contrast state.
func drawDockWritingGlyph(g C, size int, fg, inkColor color.NRGBA, style ink.Style, highlighter bool) {
	u := float32(size) / 24
	p := func(x, y float32) f32.Point { return f32.Pt(x*u, y*u) }
	poly := func(c color.NRGBA, pts ...f32.Point) {
		var path clip.Path
		path.Begin(g.Ops)
		path.MoveTo(pts[0])
		for _, q := range pts[1:] {
			path.LineTo(q)
		}
		path.Close()
		paint.FillShape(g.Ops, c, clip.Outline{Path: path.End()}.Op())
	}
	inkColor.A = fg.A
	accent := blend(fg, inkColor, .32)
	facet := blend(fg, inkColor, .16)
	if highlighter {
		// Squared shoulders and a broad, sloping chisel.
		poly(fg, p(5, 10), p(19, 10), p(19, 20), p(17, 22), p(7, 22), p(5, 20))
		poly(accent, p(7, 5), p(17, 2), p(17, 8.6), p(7, 8.6))
		poly(facet, p(7, 12), p(9, 12), p(9, 20), p(7, 20))
		return
	}
	switch style {
	case ink.Fountain:
		// Split shoulders and a flared diamond nib; the slit is negative space.
		poly(accent, p(11.35, 2), p(6.2, 9.2), p(7.7, 13), p(11.35, 13))
		poly(fg, p(12.65, 2), p(17.8, 9.2), p(16.3, 13), p(12.65, 13))
		poly(fg, p(8.4, 14.6), p(15.6, 14.6), p(15.6, 21), p(14.3, 22), p(9.7, 22), p(8.4, 21))
	case ink.Ballpoint:
		// Straight slim barrel, metal cone and a small ball at the very tip.
		poly(fg, p(8.5, 12), p(15.5, 12), p(15.5, 21), p(14.3, 22), p(9.7, 22), p(8.5, 21))
		poly(facet, p(10.65, 5.4), p(13.35, 5.4), p(15.2, 10.6), p(8.8, 10.6))
		poly(accent, p(10.85, 3.5), p(12, 2), p(13.15, 3.5), p(13.15, 4.65), p(10.85, 4.65))
	case ink.Brush:
		// A rounded ferrule meets a wide taper of asymmetrical inked bristles.
		poly(fg, p(7.2, 15.5), p(16.8, 15.5), p(15.3, 21), p(14.1, 22), p(9.9, 22), p(8.7, 21))
		var path clip.Path
		path.Begin(g.Ops)
		path.MoveTo(p(15.7, 2))
		path.CubeTo(p(15.6, 5), p(20.6, 9.5), p(15.9, 13.9))
		path.LineTo(p(8.1, 13.9))
		path.CubeTo(p(5.2, 10.8), p(6.3, 6), p(15.7, 2))
		path.Close()
		paint.FillShape(g.Ops, accent, clip.Outline{Path: path.End()}.Op())
	}
}

func (a *App) dockPrimary(w *penDockWheel, i int) dockWheelOption {
	nib := dockWheelOption{label: "Pen nib", icon: dockTipGlyph(a.cv.PenStyle, a.cv.PenColor)}
	if w.high {
		nib = dockWheelOption{label: "Highlighter pattern", icon: dockHighlighterGlyph(a.cv.HighlighterColor)}
	}
	o := [...]dockWheelOption{
		nib,
		{label: "Width", icon: dockWidthGlyph},
		{label: "Color", icon: dockColorGlyph, swatch: a.dockCurrentColor(w)},
		{label: "Saved writing presets", icon: gStar},
		{label: "Close writing options", icon: gClose},
	}[i]
	o.active = w.tab == i
	return o
}

func (a *App) dockChoice(w *penDockWheel, i int, swatches *[96]dockWheelOption) dockWheelOption {
	if i == dockWidthDown {
		return dockWheelOption{label: "Decrease width", icon: gMinus}
	}
	if i == dockWidthUp {
		return dockWheelOption{label: "Increase width", icon: gAdd}
	}
	if i == dockSavePreset {
		return dockWheelOption{label: "Save current writing preset", icon: gAdd}
	}
	if i == dockStarColor {
		pin := slices.Contains(a.cfg.PenDockColorPins, dockColorKey(a.dockCurrentColor(w)))
		if pin {
			return dockWheelOption{label: "Unpin selected color in Recent", icon: dockStarredGlyph, active: true}
		}
		return dockWheelOption{label: "Pin selected color in Recent", icon: gStar}
	}
	switch w.tab {
	case dockWheelNib:
		if w.high {
			mode := 0
			if a.cv.HighlightSnap {
				mode = 2
			} else if a.cv.SnapHoldEnabled() {
				mode = 1
			}
			return dockWheelOption{label: wheelPatterns[i], icon: wheelPatternGlyphs[i], active: i == mode}
		}
		return dockWheelOption{label: ink.StyleNames[i], icon: dockTipGlyph(ink.Style(i), a.cv.PenColor), active: int(a.cv.PenStyle) == i}
	case dockWheelSize:
		v := w.widths()[i]
		s := fmt.Sprintf("%g", v)
		return dockWheelOption{label: s + " points", number: s, active: abs(a.dockCurrentWidth(w)-v) < .05}
	case dockWheelColor:
		return swatches[i]
	case dockWheelPresets:
		f := a.cfg.PenFavs[i]
		icon := dockTipGlyph(ink.Style(max(0, min(f.Style, len(ink.StyleNames)-1))), dockNRGBA(f.Color))
		if f.Highlighter {
			icon = dockHighlighterGlyph(dockNRGBA(f.Color))
		}
		return dockWheelOption{label: fmt.Sprintf("Writing preset %d", i+1), icon: icon, swatch: dockNRGBA(f.Color), active: a.currentFav() == f}
	}
	return dockWheelOption{}
}

func (a *App) dockOptionLayout(gtx C, b *widget.Clickable, r image.Rectangle, o dockWheelOption) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(r.Size())
	b.Layout(g, func(g C) D {
		semantic.Button.Add(g.Ops)
		semantic.DescriptionOp(o.label).Add(g.Ops)
		semantic.SelectedOp(o.active).Add(g.Ops)
		fg, bg := cText, cSurface2
		if o.active {
			fg, bg = cWhite, cAccent
		}
		bounds := image.Rectangle{Max: r.Size()}
		paint.FillShape(g.Ops, bg, clip.Ellipse(bounds.Inset(gtx.Dp(2))).Op(g.Ops))
		z := min(gtx.Dp(20), r.Dx()-gtx.Dp(8))
		if o.icon != nil {
			p := op.Offset(image.Pt((r.Dx()-z)/2, (r.Dy()-z)/2)).Push(g.Ops)
			o.icon(g, z, fg)
			p.Pop()
		} else if o.swatch.A != 0 {
			d := (r.Dx() - z) / 2
			paint.FillShape(g.Ops, o.swatch, clip.Ellipse(image.Rect(d, d, d+z, d+z)).Op(g.Ops))
		} else if o.number != "" {
			layout.Center.Layout(g, func(g C) D { l := material.Caption(a.th, o.number); l.Color, l.TextSize = fg, 11; return l.Layout(g) })
		}
		if (o.icon != nil && o.swatch.A != 0) || o.starred {
			if o.starred {
				p := op.Offset(image.Pt(r.Dx()-gtx.Dp(14), 0)).Push(g.Ops)
				dockStarredGlyph(g, gtx.Dp(12), fg)
				p.Pop()
			} else {
				n := gtx.Dp(8)
				c := o.swatch
				c.A = 255
				paint.FillShape(g.Ops, c, clip.Ellipse(image.Rect(r.Dx()-n-1, r.Dy()-n-1, r.Dx()-1, r.Dy()-1)).Op(g.Ops))
			}
		}
		return D{Size: r.Size()}
	})
}
