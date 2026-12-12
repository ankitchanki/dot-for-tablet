package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"

	"dot/internal/canvas"
	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type studyMarkButton struct {
	button widget.Clickable
	seen   uint64
}

type studyPeek struct {
	mark    canvas.StudyMark
	ready   bool
	loading bool
	failed  bool
	op      paint.ImageOp
	size    image.Point
	sample  string
}

type studyLinkUI struct {
	ocr                                 studyOCR
	placement                           studyTargetPlacement
	exact                               widget.Bool
	newLink, newExcerpt, back           widget.Clickable
	close, open, remove                 widget.Clickable
	pickSpot, save, cancel              widget.Clickable
	phrase, occurrence, pageNum, filter widget.Editor
	marks                               map[*document.RawElement]*studyMarkButton
	frame, generation                   uint64
	composer, placing, working, excerpt bool
	pickTag                             byte
	spot                                f32.Point
	spotChosen                          bool
	source                              *document.Page
	problem                             string
	files                               []studyFile
	rows                                []widget.Clickable
	list                                widget.List
	filtered                            []int
	lastFilter                          string
	target                              string
	preview                             studyPeek
	history                             []studyReturn
}

func (s *studyLinkUI) dismiss() {
	s.generation++
	s.preview = studyPeek{}
}

func (s *studyLinkUI) reset() {
	s.ocr.close()
	s.dismiss()
	s.composer, s.placing, s.working = false, false, false
	s.placement = studyTargetPlacement{}
	s.marks, s.source, s.history = nil, nil, nil
	s.files, s.rows, s.filtered = nil, nil, nil
	s.problem, s.target, s.lastFilter = "", "", ""
}

func (s *studyLinkUI) push(v studyReturn) {
	const historyMax = 8
	if len(s.history) == historyMax {
		copy(s.history, s.history[1:])
		s.history[len(s.history)-1] = v
		return
	}
	s.history = append(s.history, v)
}

func (a *App) studyMenuRows(gtx C) []layout.FlexChild {
	if !touchUI || a.home || a.isPane {
		return nil
	}
	s := &a.studyLinks
	out := []layout.FlexChild{}
	if len(s.history) > 0 {
		out = append(out, layout.Rigid(func(g C) D {
			if s.back.Clicked(g) {
				a.showMenu = false
				a.studyOpen(document.StudyLink{}, true)
			}
			return a.menuRow(g, &s.back, gUndo, "Back to source", "")
		}))
	}
	if a.outlineSource() == "" {
		return out
	}
	if studyOCRAvailable() {
		out = append(out, layout.Rigid(func(g C) D {
			if s.ocr.open.Clicked(g) {
				a.startStudyOCR(g)
			}
			return a.menuRow(g, &s.ocr.open, gPageNotes, "OCR region to page notes…", "")
		}))
	}
	return append(out,
		layout.Rigid(func(g C) D {
			if s.newLink.Clicked(g) {
				a.startStudyComposer(g, false)
			}
			return a.menuRow(g, &s.newLink, gLink, "Add study link…", "")
		}),
		layout.Rigid(func(g C) D {
			if s.newExcerpt.Clicked(g) {
				a.startStudyComposer(g, true)
			}
			return a.menuRow(g, &s.newExcerpt, gPageNotes, "Send excerpt to page notes…", "")
		}),
	)
}

func (a *App) startStudyComposer(gtx C, excerpt bool) {
	if a.pane != nil && !a.pageNotesActive() {
		a.notify("Close Split View first.")
		return
	}
	p := a.doc.Pages[a.cv.Current()]
	if p.Background.Type != "pdf" || p.Background.PDFPath == "" {
		return
	}
	if _, ok := studyRelative(a.cfg.Dir(), a.path); !ok {
		a.notify("Save the source in Dot's library first.")
		return
	}
	s := &a.studyLinks
	s.dismiss()
	s.source, s.composer, s.excerpt = p, true, excerpt
	s.placing, s.working, s.spotChosen = false, false, false
	s.exact = widget.Bool{}
	s.placement = studyTargetPlacement{}
	s.problem, s.target = "", ""
	s.phrase = widget.Editor{SingleLine: true, MaxLen: 640}
	s.occurrence = widget.Editor{SingleLine: true, MaxLen: 3, Filter: "0123456789"}
	s.pageNum = widget.Editor{SingleLine: true, MaxLen: 8, Filter: "0123456789"}
	s.pageNum.SetText("1")
	s.filter = widget.Editor{SingleLine: true, MaxLen: 120}
	s.files, s.rows, s.filtered, s.lastFilter = nil, nil, nil, ""
	s.list = widget.List{List: layout.List{Axis: layout.Vertical}}
	a.showMenu = false
	if !excerpt {
		owner, root, generation := a.doc, a.cfg.Dir(), s.generation
		a.async(func() func() {
			files := studyCatalog(root)
			return func() {
				if a.doc == owner && s.generation == generation && s.composer {
					s.files, s.rows = files, make([]widget.Clickable, len(files))
					s.filterCatalog(true)
				}
			}
		})
	}
	gtx.Execute(op.InvalidateCmd{})
}

func (s *studyLinkUI) filterCatalog(force bool) {
	q := strings.ToLower(strings.TrimSpace(s.filter.Text()))
	if q == s.lastFilter && !force {
		return
	}
	s.lastFilter, s.filtered = q, s.filtered[:0]
	for i, f := range s.files {
		if q == "" || strings.Contains(strings.ToLower(f.rel), q) {
			s.filtered = append(s.filtered, i)
		}
	}
	s.list.Position = layout.Position{}
}

func (a *App) cancelStudyComposer(gtx C) {
	s := &a.studyLinks
	s.dismiss()
	s.composer, s.placing, s.working = false, false, false
	s.placement = studyTargetPlacement{}
	if gtx.Source.Focused(&s.phrase) || gtx.Source.Focused(&s.occurrence) ||
		gtx.Source.Focused(&s.pageNum) || gtx.Source.Focused(&s.filter) {
		gtx.Execute(key.FocusCmd{})
	}
}

func (a *App) commitStudyComposer(gtx C) {
	s := &a.studyLinks
	if s.working {
		return
	}
	p := s.source
	srcIdx := pIndex(a.doc, p)
	if srcIdx < 0 {
		s.problem = "Source page changed. Open a fresh link."
		return
	}
	rel, ok := studyRelative(a.cfg.Dir(), a.path)
	if !ok {
		s.problem = "Save this source to Dot's library first."
		return
	}
	phrase := strings.TrimSpace(s.phrase.Text())
	if s.excerpt && phrase == "" {
		s.problem = "Enter the passage as it appears in this page's text."
		return
	}
	if !s.excerpt && phrase == "" && !s.spotChosen {
		s.problem = "Enter the exact text, or tap Pick marker spot."
		return
	}
	target := document.StudyLink{}
	if !s.excerpt {
		n, _ := strconv.Atoi(s.pageNum.Text())
		if s.target == "" || n <= 0 {
			s.problem = "Choose a library file and enter its page number."
			return
		}
		target = document.StudyLink{Path: s.target, Anchor: document.StudyAnchor{Page: n - 1}}
	}
	s.working, s.problem = true, ""
	generation, root, owner := s.generation, a.cfg.Dir(), a.doc
	pdfPath, pdfPage, w, h := p.Background.PDFPath, p.Background.PDFPage, p.Width, p.Height
	occurrence, _ := strconv.Atoi(s.occurrence.Text())
	marker := s.spot
	excerpt, exact := s.excerpt, s.exact.Value
	gtx.Execute(key.FocusCmd{})
	a.async(func() func() {
		var result studyPhrase
		var placement studyTargetPlacement
		var msg string
		if phrase != "" {
			var err error
			result, err = lookupStudyPhrase(pdfPath, pdfPage, w, h, phrase, occurrence)
			if err != nil {
				msg = err.Error()
			}
		}
		if msg == "" && !excerpt {
			t, err := openStudyDoc(root, target)
			if err != nil {
				msg = "Couldn't open the destination page. Check the file and page number."
			} else {
				target.Anchor.PageID = t.doc.Pages[t.page].ID
				target.Caption = result.text
				if exact {
					tp := t.doc.Pages[t.page]
					placement = studyTargetPlacement{owner: owner, source: p, sourceIndex: srcIdx, target: target, phrase: result, marker: marker}
					if !tp.Infinite && tp.Width > 0 && tp.Height > 0 {
						data := studyPreview(t)
						if data.img != nil {
							placement.w, placement.h = tp.Width, tp.Height
							placement.img, placement.size = paint.NewImageOp(data.img), data.img.Bounds().Size()
						}
					}
				}
			}
		}
		return func() {
			if s.generation != generation || a.doc != owner || !s.composer || a.home {
				return
			}
			s.working = false
			if msg != "" {
				s.problem = msg
				return
			}
			if exact && !excerpt {
				s.placement = placement
				return
			}
			s.composer = false
			if excerpt {
				source := document.StudyLink{Path: rel, Anchor: document.StudyAnchor{Page: srcIdx, PageID: p.ID, Box: studyBox(result.box)}}
				a.openPDFPageNotesThen(p, func(q *App) {
					if !q.cv.AddStudyExcerpt(result.text, source) {
						a.notify("This notes page has no room. Make space and retry.")
					}
				})
				return
			}
			a.addStudyAnnotation(owner, p, srcIdx, marker, result, target)
		}
	})
}

func (a *App) addStudyAnnotation(owner *document.Document, p *document.Page, srcIdx int, marker f32.Point, result studyPhrase, target document.StudyLink) {
	if a.doc != owner || pIndex(a.doc, p) != srcIdx {
		a.notify("The source page changed. Create the link again.")
		return
	}
	if result.text != "" {
		marker = result.box.Min
	}
	item := document.NewStudyLink(marker, result.box, target)
	l := p.WritingLayer()
	a.hist.Do(owner, &document.AddItem{Page: p, Layer: l, Item: item})
	if result.text != "" {
		a.cv.ScrollToStudyAnchor(document.StudyAnchor{Page: srcIdx, Box: studyBox(result.box)})
	}
	a.notify("Study link added")
}

func pIndex(d *document.Document, page *document.Page) int {
	for i, p := range d.Pages {
		if p == page {
			return i
		}
	}
	return -1
}

func (a *App) peekStudyLink(g C, mark canvas.StudyMark) {
	if a.pageNotesParent != nil {
		parent := a.pageNotesParent
		if rel, ok := studyRelative(parent.cfg.Dir(), parent.path); ok && rel == mark.Target.Path &&
			parent.cv.ScrollToStudyAnchor(mark.Target.Anchor) {
			parent.pageNotes.narrowWriting = false
			parent.paneActive = false
			parent.redraw()
			return
		}
	}
	s := &a.studyLinks
	s.dismiss()
	s.preview = studyPeek{mark: mark, loading: true}
	root, owner, gen := a.cfg.Dir(), a.doc, s.generation
	link := mark.Target
	a.async(func() func() {
		dst, err := openStudyDoc(root, link)
		var data studyPeekData
		if err == nil {
			data = studyPreview(dst)
		}
		return func() {
			if a.doc != owner || s.generation != gen || a.home {
				return
			}
			s.preview.loading, s.preview.ready, s.preview.failed = false, err == nil, err != nil
			s.preview.sample = data.sample
			if data.img != nil {
				s.preview.op, s.preview.size = paint.NewImageOp(data.img), data.img.Bounds().Size()
			}
		}
	})
	g.Execute(op.InvalidateCmd{})
}

func (a *App) studyLinksView(gtx C) {
	if !touchUI {
		return
	}
	s := &a.studyLinks
	if !a.showMenu && !a.settingsUI.over && !a.showHelp && !a.linkUI.on && !a.findUI.on && !a.pdfSticky.show &&
		!a.paletteUI.on && !s.composer && !a.cv.Editing() && !a.cv.ZoomWindowOn() {
		s.frame++
		if rect, expires := a.cv.StudyFocus(gtx.Now); !rect.Empty() {
			highlight := cAccent
			highlight.A = 66
			paint.FillShape(gtx.Ops, highlight, clip.UniformRRect(rect.Inset(-2), gtx.Dp(4)).Op(gtx.Ops))
			gtx.Execute(op.InvalidateCmd{At: expires})
		}
		a.cv.VisitStudyMarks(func(m canvas.StudyMark) { a.studyMarkView(gtx, m) })
		for item, b := range s.marks {
			if b.seen != s.frame {
				delete(s.marks, item)
			}
		}
		if s.preview.mark.Item != nil {
			a.studyPeekCard(gtx)
		} else if len(s.history) > 0 && !a.focus {
			// Fixed-position explicit Back, also available in the reader menu.
			at(gtx, layout.S, layout.Inset{Bottom: 16}, func(g C) D {
				if s.back.Clicked(g) {
					a.studyOpen(document.StudyLink{}, true)
					g.Execute(op.InvalidateCmd{})
				}
				return a.chip(g, &s.back, "Back to source", false)
			})
		}
	}
}

func (a *App) studyMarkView(gtx C, m canvas.StudyMark) {
	d := gtx.Dp(34)
	at := image.Pt(int(m.Point.X), int(m.Point.Y))
	textMark := m.Width > 0 && m.Height > 0
	r := image.Rectangle{Min: at, Max: at.Add(image.Pt(d, d))}
	if textMark {
		r.Max = r.Min.Add(image.Pt(max(d/2, int(m.Width)), max(d/2, int(m.Height))))
	} else if m.Item.Name == "text" {
		// The backlink lives in the page's left margin.
		r = r.Sub(image.Pt(d/2, 0))
	}
	r = r.Intersect(image.Rectangle{Max: gtx.Constraints.Max})
	if r.Empty() {
		return
	}
	for _, overlay := range [...]image.Rectangle{a.lastDock, a.tourUI.actions, a.tourUI.zoom, a.tourUI.menu} {
		if !overlay.Empty() && r.Overlaps(overlay) {
			return
		}
	}
	s := &a.studyLinks
	if s.marks == nil {
		s.marks = make(map[*document.RawElement]*studyMarkButton)
	}
	b := s.marks[m.Item]
	if b == nil {
		b = &studyMarkButton{}
		s.marks[m.Item] = b
	}
	b.seen = s.frame
	if b.button.Clicked(gtx) {
		a.peekStudyLink(gtx, m)
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(r.Size())
	defer clip.Rect{Max: r.Size()}.Push(gtx.Ops).Pop()
	// A link hit is a control: stylus taps must not ink underneath.
	b.button.Layout(g, func(g C) D {
		label := "Preview linked study material"
		if m.Item.Name == "text" {
			label = "Go to source passage"
		}
		semantic.DescriptionOp(label).Add(g.Ops)
		if textMark {
			y := min(r.Dy()-1, max(0, int(m.Height)-1))
			line := image.Rect(0, y, r.Dx(), min(r.Dy(), y+max(1, g.Dp(2))))
			paint.FillShape(g.Ops, cAccent, clip.Rect(line).Op())
		} else {
			in := g.Dp(4)
			button := image.Rectangle{Max: r.Size()}.Inset(in)
			paint.FillShape(g.Ops, cSurface, clip.UniformRRect(button, g.Dp(7)).Op(g.Ops))
			p := op.Offset(button.Min.Add(image.Pt(g.Dp(5), g.Dp(5)))).Push(g.Ops)
			gLink(g, max(1, min(button.Dx(), button.Dy())-g.Dp(10)), cAccent)
			p.Pop()
		}
		return D{Size: r.Size()}
	})
}

func studyField(a *App, g C, ed *widget.Editor, hint string) D {
	return layout.Inset{Top: 5, Bottom: 3}.Layout(g, func(g C) D {
		r := op.Record(g.Ops)
		d := layout.Inset{Top: 7, Bottom: 7, Left: 8, Right: 8}.Layout(g, func(g C) D {
			g.Constraints.Min.X = g.Constraints.Max.X
			e := material.Editor(a.th, ed, hint)
			e.TextSize, e.Color, e.HintColor = unit.Sp(14), cText, cMuted
			return e.Layout(g)
		})
		c := r.Stop()
		paint.FillShape(g.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: d.Size}, g.Dp(8)).Op(g.Ops))
		c.Add(g.Ops)
		return d
	})
}

func (a *App) studyComposerView(gtx C) {
	s := &a.studyLinks
	if s.ocr.stage != 0 {
		a.studyOCRView(gtx)
		return
	}
	if !touchUI || !s.composer {
		return
	}
	if s.placement.owner != nil {
		a.studyTargetPlacementView(gtx)
		return
	}
	if s.placing {
		if a.studyPlacement(gtx) {
			s.placing = false
		}
		return
	}
	for _, field := range []*widget.Editor{&s.phrase, &s.occurrence, &s.filter, &s.pageNum} {
		for {
			if _, ok := field.Update(gtx); !ok {
				break
			}
		}
	}
	s.filterCatalog(false)
	s.exact.Update(gtx)
	if s.cancel.Clicked(gtx) {
		a.cancelStudyComposer(gtx)
		return
	}
	if s.pickSpot.Clicked(gtx) && !s.working {
		s.placing = true
		gtx.Execute(key.FocusCmd{})
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	if s.save.Clicked(gtx) {
		a.commitStudyComposer(gtx)
	}
	screen := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, color.NRGBA{A: 98}, clip.Rect{Max: screen}.Op())
	block(gtx, image.Rectangle{Max: screen}, 0)
	at(gtx, layout.Center, layout.Inset{Left: 8, Right: 8}, func(x C) D {
		x.Constraints.Min = image.Point{}
		x.Constraints.Max.X = max(0, min(x.Constraints.Max.X, x.Dp(470)))
		return card(x, func(g C) D {
			g.Constraints.Min.X = g.Constraints.Max.X
			title, hint := "New study link", "Exact keyword or phrase on this PDF page"
			if s.excerpt {
				title, hint = "Send excerpt to page notes", "Exact passage on this PDF page"
			}
			children := []layout.FlexChild{
				layout.Rigid(func(g C) D { return a.text(g, title, cText, 18) }),
				layout.Rigid(func(g C) D { return studyField(a, g, &s.phrase, hint) }),
				layout.Rigid(func(g C) D { return studyField(a, g, &s.occurrence, "Occurrence number (only if repeated)") }),
			}
			if !s.excerpt {
				children = append(children,
					layout.Rigid(func(g C) D {
						label := "Pick marker spot"
						if s.spotChosen {
							label = "Marker placed · move"
						}
						return a.chip(g, &s.pickSpot, label, s.spotChosen)
					}),
					layout.Rigid(func(g C) D { return studyField(a, g, &s.filter, "Search saved PDFs and notebooks") }),
					layout.Flexed(1, func(g C) D { return a.studyTargetList(g) }),
					layout.Rigid(func(g C) D { return studyField(a, g, &s.pageNum, "Destination page number") }),
					layout.Rigid(func(g C) D {
						check := material.CheckBox(a.th, &s.exact, "Choose exact spot on destination")
						check.TextSize, check.Color = 13, cText
						return check.Layout(g)
					}),
				)
			}
			if s.problem != "" {
				children = append(children, layout.Rigid(func(g C) D { return a.text(g, s.problem, cDanger, 12) }))
			}
			children = append(children, layout.Rigid(func(g C) D {
				return layout.Flex{Spacing: layout.SpaceBetween, Alignment: layout.Middle}.Layout(g,
					layout.Rigid(func(g C) D { return a.chip(g, &s.cancel, "Cancel", false) }),
					layout.Rigid(func(g C) D {
						if s.working {
							return a.text(g, "Checking page…", cMuted, 13)
						}
						label := "Create link"
						if s.excerpt {
							label = "Send to notes"
						}
						return a.chip(g, &s.save, label, true)
					}))
			}))
			return layout.Flex{Axis: layout.Vertical}.Layout(g, children...)
		})
	})
}

func (a *App) studyTargetList(g C) D {
	s := &a.studyLinks
	if len(s.filtered) == 0 {
		msg := "No matching library files."
		if s.rows == nil {
			msg = "Finding saved files…"
		}
		return a.text(g, msg, cMuted, 13)
	}
	g.Constraints.Min.Y = 0
	g.Constraints.Max.Y = min(g.Constraints.Max.Y, g.Dp(143))
	if g.Constraints.Max.Y <= 0 {
		return D{}
	}
	return material.List(a.th, &s.list).Layout(g, len(s.filtered), func(g C, idx int) D {
		i := s.filtered[idx]
		file, b := s.files[i], &s.rows[i]
		if b.Clicked(g) {
			s.target = file.rel
			g.Execute(op.InvalidateCmd{})
		}
		return b.Layout(g, func(g C) D {
			name := file.rel
			if s.target == file.rel {
				name = "✓ " + name
			}
			l := material.Body2(a.th, name)
			l.Color, l.TextSize, l.MaxLines = cText, 13, 1
			return layout.Inset{Top: 7, Bottom: 7, Left: 6}.Layout(g, l.Layout)
		})
	})
}

func (a *App) studyPlacement(gtx C) bool {
	s := &a.studyLinks
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &s.pickTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		ev := e.(pointer.Event)
		at, on := a.cv.StudyPoint(s.source, ev.Position)
		if on {
			s.spot, s.spotChosen = at, true
			s.phrase.SetText("")
			gtx.Execute(op.InvalidateCmd{})
			return true
		}
	}
	c := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.pickTag)
	pointer.CursorCrosshair.Add(gtx.Ops)
	c.Pop()
	done := false
	at(gtx, layout.N, layout.Inset{Top: 52}, func(g C) D {
		return card(g, func(g C) D {
			if s.cancel.Clicked(g) {
				done = true
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(g,
				layout.Rigid(func(g C) D { return a.text(g, "Tap a spot on the original PDF", cText, 13) }),
				layout.Rigid(func(g C) D { return a.chip(g, &s.cancel, "Cancel", false) }),
			)
		})
	})
	return done
}

func (a *App) studyPeekCard(gtx C) {
	s := &a.studyLinks
	p := &s.preview
	if s.close.Clicked(gtx) {
		s.dismiss()
		return
	}
	if s.remove.Clicked(gtx) && p.mark.Item.Name == document.StudyLinkName {
		m := p.mark
		if pIndex(a.doc, m.Page) >= 0 {
			for _, layer := range m.Page.Layers {
				if layer != m.Layer {
					continue
				}
				for _, item := range layer.Items {
					if item == m.Item {
						a.hist.Do(a.doc, &document.RemoveItem{Page: m.Page, Layer: m.Layer, Item: m.Item})
						break
					}
				}
			}
		}
		s.dismiss()
		return
	}
	if p.ready && s.open.Clicked(gtx) {
		a.studyOpen(p.mark.Target, false)
		return
	}
	dir := layout.E
	if gtx.Constraints.Max.X < gtx.Dp(780) {
		dir = layout.S
	}
	at(gtx, dir, layout.Inset{Right: 12, Left: 12, Bottom: 45, Top: 45}, func(x C) D {
		x.Constraints.Min = image.Point{}
		x.Constraints.Max.X = max(0, min(x.Constraints.Max.X, x.Dp(295)))
		link := p.mark.Target
		return card(x, func(g C) D {
			g.Constraints.Min.X = g.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(g,
				layout.Rigid(func(g C) D {
					l := material.Body1(a.th, filepath.Base(link.Path))
					l.Color, l.MaxLines = cText, 1
					return l.Layout(g)
				}),
				layout.Rigid(func(g C) D {
					msg := fmt.Sprintf("Page %d", link.Anchor.Page+1)
					if p.loading {
						msg = "Loading preview…"
					}
					if p.failed {
						msg = "Linked file or page unavailable."
					}
					return a.text(g, msg, cMuted, 13)
				}),
				layout.Rigid(func(g C) D {
					if p.size != (image.Point{}) {
						g.Constraints.Min = image.Point{}
						g.Constraints.Max.Y = min(g.Constraints.Max.Y, g.Dp(165))
						return widget.Image{Src: p.op, Fit: widget.Contain, Position: layout.Center}.Layout(g)
					}
					if p.sample != "" {
						l := material.Body2(a.th, p.sample)
						l.Color, l.MaxLines = cText, 4
						return l.Layout(g)
					}
					return D{}
				}),
				layout.Rigid(func(g C) D {
					return layout.Flex{Spacing: layout.SpaceBetween}.Layout(g,
						layout.Rigid(func(g C) D {
							if p.mark.Item.Name != document.StudyLinkName {
								return D{}
							}
							return a.chip(g, &s.remove, "Remove", false)
						}),
						layout.Rigid(func(g C) D { return a.chip(g, &s.close, "Close", false) }),
						layout.Rigid(func(g C) D {
							if !p.ready {
								return D{}
							}
							return a.chip(g, &s.open, "Open", true)
						}))
				}))
		})
	})
}
