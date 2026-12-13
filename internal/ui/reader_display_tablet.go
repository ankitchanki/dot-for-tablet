//go:build (android && dottablet) || tabletpreview

package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"io"
	"os"
	"path/filepath"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/document"
)

type readerDisplayState struct {
	on, spacingDrag              bool
	doc                          *document.Document
	page                         *document.Page
	open, close, add, more, menu widget.Clickable
	colors, styles               [4]widget.Clickable
	spacing                      widget.Float
	list                         widget.List
	panel                        image.Rectangle
}

var readerPaperColors = [...]struct {
	label string
	color color.NRGBA
}{
	{"White paper", document.White}, {"Cream paper", rgb(0xfff5dc)},
	{"Sage paper", rgb(0xd5e8d5)}, {"Dark paper", rgb(0x242422)},
}

var readerPaperStyles = [...]struct {
	label string
	style document.Style
}{
	{"Blank", document.StylePlain}, {"Ruled", document.StyleRuled},
	{"Grid", document.StyleGraph}, {"Dotted", document.StyleDotted},
}

func (a *App) readerDisplayOpen() bool { return a.pageDisplay.on }

func (a *App) closeReaderDisplay() {
	s := &a.pageDisplay
	s.on, s.spacingDrag, s.doc, s.page = false, false, nil, nil
	s.panel = image.Rectangle{}
	s.spacing = widget.Float{}
	s.list.Position = layout.Position{}
}

func (a *App) readerCurrentPage() *document.Page {
	if a.home || a.doc == nil || a.cv == nil || a.loading != "" {
		return nil
	}
	n := a.cv.Current()
	if n < 0 || n >= len(a.doc.Pages) {
		return nil
	}
	return a.doc.Pages[n]
}

// readerDisplayButton can be placed in either reader header. Layout is the
// first reader of this button's clicks; other click handlers don't consume it.
func (a *App) openReaderDisplay() {
	if p := a.readerCurrentPage(); p != nil {
		s := &a.pageDisplay
		s.on, s.doc, s.page = true, a.doc, p
		a.showMenu, a.showSetup, a.showStyle, a.showHelp = false, false, false, false
		a.stickerUI.on = false
		a.findUI.on = false
	}
}

func (a *App) readerDisplayMenuEntry(g C) D {
	if a.pageDisplay.menu.Clicked(g) {
		a.openReaderDisplay()
		g.Execute(op.InvalidateCmd{})
	}
	return a.menuRow(g, &a.pageDisplay.menu, gSun, "Page Style & Display", "")
}

func (a *App) readerDisplayButton(gtx C) D {
	s := &a.pageDisplay
	if s.open.Clicked(gtx) {
		if s.on {
			a.closeReaderDisplay()
		} else {
			a.openReaderDisplay()
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	return a.iconBtnFeedback(gtx, &s.open, gSun, s.on, "Page Style & Display", false)
}

func readerDisplayRect(gtx C, anchor, avoid image.Rectangle) image.Rectangle {
	b := image.Rectangle{Max: gtx.Constraints.Max}.Inset(gtx.Dp(8))
	t := max(b.Min.Y, anchor.Max.Y+gtx.Dp(8))
	w := min(gtx.Dp(292), b.Dx())
	if w < gtx.Dp(176) || t+gtx.Dp(94) > b.Max.Y {
		return image.Rectangle{}
	}
	h := min(gtx.Dp(386), b.Max.Y-t)
	x := min(b.Max.X-w, max(b.Min.X, anchor.Min.X+anchor.Dx()/2-w*9/10))
	r := image.Rect(x, t, x+w, t+h)
	if !avoid.Empty() && r.Overlaps(avoid) {
		if lim := avoid.Min.X - gtx.Dp(7); lim-b.Min.X >= gtx.Dp(176) {
			w = min(w, lim-b.Min.X)
			r.Min.X, r.Max.X = lim-w, lim
		} else if right := avoid.Max.X + gtx.Dp(7); b.Max.X-right >= gtx.Dp(176) {
			w = min(w, b.Max.X-right)
			r.Min.X, r.Max.X = right, right+w
		}
	}
	return r
}

func (a *App) readerDisplayView(gtx C, anchor image.Rectangle) {
	s := &a.pageDisplay
	if !s.on {
		return
	}
	p := a.readerCurrentPage()
	if p == nil || p != s.page || s.doc != a.doc || s.close.Clicked(gtx) || a.settingsUI.over || a.exportUI.on || a.readerExportOpen() ||
		a.showMenu || a.showSetup || a.findUI.on || a.stickerUI.on || a.paletteUI.on {
		a.closeReaderDisplay()
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	if anchor.Empty() {
		w := gtx.Constraints.Max.X - gtx.Dp(10)
		anchor = image.Rect(w-gtx.Dp(38), gtx.Dp(8), w, gtx.Dp(43))
	}
	r := readerDisplayRect(gtx, anchor, a.pagesPopup.panel)
	s.panel = r
	if r.Empty() {
		a.closeReaderDisplay()
		return
	}

	if p.Background.Type != "pdf" {
		for i, swatch := range readerPaperColors {
			if s.colors[i].Clicked(gtx) && p.Background.Type == "solid" && p.Background.Color != swatch.color {
				a.readerPageFormat(p, func(b *document.Background) { b.Color = swatch.color })
			}
		}
		for i, style := range readerPaperStyles {
			if s.styles[i].Clicked(gtx) && (p.Background.Type != "solid" || p.Background.Style != style.style) {
				a.readerPageFormat(p, func(b *document.Background) {
					b.Type, b.Style = "solid", style.style
					b.ImagePath, b.Soften = "", 0
				})
				s.spacingDrag = false
			}
		}
		if s.add.Clicked(gtx) {
			a.closeReaderDisplay()
			a.chooseReaderDisplayImage(p)
			gtx.Execute(op.InvalidateCmd{})
			return
		}
		if s.more.Clicked(gtx) {
			a.closeReaderDisplay()
			a.allPages, a.showSetup, a.showPages = false, true, false
			a.setupList.Position = layout.Position{}
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	grid := p.Background.Type == "solid" &&
		(p.Background.Style == document.StyleGraph || p.Background.Style == document.StyleDotted)
	if grid {
		s.spacing.SetDeferTouch(true)
		if s.spacing.Update(gtx) {
			s.spacingDrag = true
		}
		if s.spacingDrag && !s.spacing.Dragging() {
			s.spacingDrag = false
			if step := readerGridStep(s.spacing.Value); step != p.Background.GridStep {
				a.readerPageFormat(p, func(b *document.Background) { b.GridStep = step })
			}
		}
		if !s.spacingDrag {
			s.spacing.Value = (p.Background.EffectiveGridStep() - document.MinGridStep) /
				(document.MaxGridStep - document.MinGridStep)
		}
	}

	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	box := image.Rectangle{Max: r.Size()}
	surface(gtx, box, gtx.Dp(15))
	defer clip.UniformRRect(box, gtx.Dp(15)).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(r.Size())
	layout.Inset{Top: 7, Right: 12, Bottom: 10, Left: 12}.Layout(g, func(g C) D {
		// The List bounds and scrolls the entire panel in short landscape
		// and with Android display/font scaling, including the last row.
		s.list.Axis = layout.Vertical
		ws := a.readerDisplayRows(p, grid)
		return material.List(a.th, &s.list).Layout(g, len(ws), func(g C, i int) D { return ws[i](g) })
	})
}

func (a *App) readerDisplayRows(p *document.Page, grid bool) []layout.Widget {
	s := &a.pageDisplay
	title := func(t string) layout.Widget {
		return func(g C) D {
			return layout.Inset{Top: 5, Bottom: 5}.Layout(g, func(g C) D { return a.refLabel(g, t, 13, true, cText) })
		}
	}
	rule := func(g C) D {
		q := image.Pt(g.Constraints.Max.X, 1)
		paint.FillShape(g.Ops, cBorder, clip.Rect{Max: q}.Op())
		return D{Size: q}
	}
	note := func(t string) layout.Widget {
		return func(g C) D {
			return layout.Inset{Top: 8, Bottom: 6}.Layout(g, func(g C) D {
				return a.text(g, t, cMuted, 12)
			})
		}
	}
	rows := []layout.Widget{
		func(g C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(g,
				layout.Flexed(1, func(g C) D { return a.refLabel(g, "Page Style & Display", 14, true, cText) }),
				layout.Rigid(func(g C) D { return a.iconBtnFeedback(g, &s.close, gClose, false, "Close page display", false) }),
			)
		}, rule,
	}
	if p.Background.Type == "pdf" {
		return append(rows, note("The original PDF page keeps its own colors and layout. Paper settings apply to notebook pages."))
	}
	rows = append(rows, title("Paper & Color Theme"))
	if p.Background.Type == "solid" {
		rows = append(rows, func(g C) D {
			var cells []layout.FlexChild
			for i, swatch := range readerPaperColors {
				cells = append(cells, layout.Flexed(1, func(g C) D {
					return a.readerDisplayCell(g, &s.colors[i], swatch.label, p.Background.Color == swatch.color,
						func(g C, size image.Point) {
							d := min(g.Dp(42), min(size.X, size.Y)-g.Dp(7))
							r := image.Rectangle{Max: image.Pt(d, d)}.Add(size.Sub(image.Pt(d, d)).Div(2))
							paint.FillShape(g.Ops, cBorder, clip.Ellipse(r.Inset(-1)).Op(g.Ops))
							paint.FillShape(g.Ops, swatch.color, clip.Ellipse(r).Op(g.Ops))
							if p.Background.Color == swatch.color {
								ink := rgb(0x242422)
								if document.IsDark(swatch.color) {
									ink = document.White
								}
								p := r.Min.Add(image.Pt(d, d).Sub(image.Pt(g.Dp(19), g.Dp(19))).Div(2))
								defer op.Offset(p).Push(g.Ops).Pop()
								gDone(g, g.Dp(19), ink)
							}
						})
				}))
			}
			return layout.Flex{}.Layout(g, cells...)
		})
	} else {
		rows = append(rows, note("This page uses an image. Choose a paper layout to replace it, or import another image."))
	}
	rows = append(rows, rule, title("Page Layout & Template"), func(g C) D {
		cells := make([]layout.FlexChild, 0, len(readerPaperStyles))
		for i, style := range readerPaperStyles {
			cells = append(cells, layout.Flexed(1, func(g C) D {
				return a.readerDisplayCell(g, &s.styles[i], style.label, p.Background.Type == "solid" && p.Background.Style == style.style,
					func(g C, size image.Point) { readerStyleGlyph(g, size, style.style) })
			}))
		}
		return layout.Flex{}.Layout(g, cells...)
	})
	if grid {
		rows = append(rows, func(g C) D {
			step := readerGridStep(s.spacing.Value)
			if step == 0 {
				step = document.GridSpacing
			}
			return a.slider(g, &s.spacing, "Grid / Dot Spacing", fmt.Sprintf("%.1f mm", step*25.4/72))
		})
	} else {
		rows = append(rows, note("Grid / Dot Spacing is available on grid and dotted paper."))
	}
	return append(rows, rule,
		func(g C) D { return a.menuRow(g, &s.add, gImage, "Import Image…", "") },
		func(g C) D { return a.menuRow(g, &s.more, gSetup, "Custom Template…", "") })
}

func (a *App) readerDisplayCell(g C, c *widget.Clickable, label string, on bool, draw func(C, image.Point)) D {
	return layout.Inset{Left: 2, Right: 2, Top: 2, Bottom: 5}.Layout(g, func(g C) D {
		g.Constraints.Min.Y = 0
		return c.Layout(g, func(g C) D {
			sz := image.Pt(g.Constraints.Max.X, g.Dp(48))
			semantic.Button.Add(g.Ops)
			semantic.DescriptionOp(label).Add(g.Ops)
			semantic.SelectedOp(on).Add(g.Ops)
			fill, line := cSurface, cBorder
			if on {
				fill, line = cSurface2, cAccent
			} else if c.Hovered() {
				fill = cSurface2
			}
			refRect(g, image.Rectangle{Max: sz}, g.Dp(9), fill, line)
			if sz.X >= g.Dp(20) {
				draw(g, sz)
			}
			return D{Size: sz}
		})
	})
}

func readerStyleGlyph(g C, size image.Point, style document.Style) {
	d := min(g.Dp(24), size.X-4)
	pad := size.Sub(image.Pt(d, d)).Div(2)
	s := image.Rectangle{Max: image.Pt(d, d)}.Add(pad)
	draw := func(x, y, w, h int) {
		paint.FillShape(g.Ops, cMuted, clip.Rect(image.Rect(x, y, x+w, y+h)).Op())
	}
	switch style {
	case document.StylePlain:
		refRect(g, s.Inset(d/7), g.Dp(3), color.NRGBA{}, cMuted)
	case document.StyleRuled, document.StyleGraph:
		for i := 1; i <= 4; i++ {
			draw(pad.X+1, pad.Y+i*d/5, d-2, 1)
		}
		if style == document.StyleGraph {
			for i := 1; i <= 4; i++ {
				draw(pad.X+i*d/5, pad.Y+1, 1, d-2)
			}
		}
	case document.StyleDotted:
		for row := 1; row <= 4; row++ {
			for col := 1; col <= 4; col++ {
				draw(pad.X+col*d/5, pad.Y+row*d/5, 2, 2)
			}
		}
	}
}

func readerGridStep(v float32) float32 {
	v = min(1, max(0, v))
	step := v*(document.MaxGridStep-document.MinGridStep) + document.MinGridStep
	if step > document.GridSpacing-0.2 && step < document.GridSpacing+0.2 {
		return 0
	}
	return step
}

// readerPageFormat is intentionally current-page only. Page Setup's separate
// all-pages flag is never consulted by the quick popover.
func (a *App) readerPageFormat(p *document.Page, mutate func(*document.Background)) bool {
	if p == nil || p != a.readerCurrentPage() || p.Background.Type == "pdf" {
		return false
	}
	old := p.Format()
	next := old
	mutate(&next.Background)
	a.cv.ClearSelection()
	a.hist.Do(a.doc, &document.SetFormat{Pages: []*document.Page{p}, Old: []document.PageFormat{old}, New: []document.PageFormat{next}})
	if document.IsDark(old.Background.Color) != document.IsDark(next.Background.Color) {
		a.matchInk(p)
	}
	return true
}

// A picker result is bound to the page that opened it. Switching tabs or
// to a PDF while Android Files is open cannot retarget the result.
func (a *App) chooseReaderDisplayImage(p *document.Page) {
	doc, dir := a.doc, filepath.Join(a.cfg.Dir(), ".backgrounds")
	a.async(func() func() {
		rc, err := a.chooseFile("png", "jpg", "jpeg", "gif")
		if err != nil {
			return a.pickFailed(err)
		}
		defer rc.Close()
		path, err := storeReaderDisplayImage(dir, rc)
		if err != nil {
			return func() { a.notify("Couldn't use image: " + err.Error()) }
		}
		return func() {
			if a.doc != doc || !a.readerPageFormat(p, func(b *document.Background) {
				b.Type, b.ImagePath, b.Soften = "pixmap", path, 0.2
			}) {
				_ = os.Remove(path)
			}
		}
	})
}

func storeReaderDisplayImage(dir string, r io.Reader) (string, error) {
	const maxBytes = 24 << 20
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "reader-image-*")
	if err != nil {
		return "", err
	}
	success := false
	defer func() {
		_ = f.Close()
		if !success {
			_ = os.Remove(f.Name())
		}
	}()
	// Fixed buffers also avoid the Android picker JNI allocation loop.
	buf := make([]byte, 64<<10)
	total, idle := 0, 0
	for {
		n, e := r.Read(buf)
		total += n
		if total > maxBytes {
			return "", errors.New("image is larger than 24 MB")
		}
		if n > 0 {
			if _, w := f.Write(buf[:n]); w != nil {
				return "", w
			}
			idle = 0
		} else if idle++; idle >= 100 {
			return "", io.ErrNoProgress
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	cfg, fmtName, err := image.DecodeConfig(f)
	if err != nil || (fmtName != "png" && fmtName != "jpeg" && fmtName != "gif") ||
		cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8000 || cfg.Height > 8000 ||
		int64(cfg.Width)*int64(cfg.Height) > 24_000_000 {
		return "", errors.New("use a PNG, JPEG or GIF of at most 24 megapixels")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if _, _, err = image.Decode(f); err != nil {
		return "", errors.New("the image is incomplete or damaged")
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	success = true
	return f.Name(), nil
}
