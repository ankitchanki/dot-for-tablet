package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/document"
	"dot/internal/marks"
)

var (
	gPageNotes     = iconGlyph(icons.EditorModeEdit)
	gPageNotePaper = iconGlyph(icons.ActionDescription)
)

type pageNoteButton struct {
	click widget.Clickable
	seen  uint64
}

type pdfPageNotesState struct {
	source                              string
	icons                               map[*document.Page]*pageNoteButton
	fingerprints                        map[string]pdfPageNoteFingerprint
	frame                               uint64
	request                             uint64
	opening                             bool
	page                                int
	narrowWriting                       bool
	paper, close                        widget.Clickable
	marginButton                        widget.Clickable
	paperMargins                        widget.Clickable
	readerBack, readerPages, readerMore widget.Clickable
	readerAnchor, readerMoreAnchor      image.Rectangle
	hoverLeft, hoverRight               struct{ side bool }
	hovered, hoverRightSide             bool
	marginPath                          string
	margin                              marks.PDFMargin
	marginDrag                          pageMarginDrag
}

func (a *App) pageNotesActive() bool {
	return a.pane != nil && a.pane.pageNotesParent == a
}

func pageNoteRect(r image.Rectangle, controls []image.Rectangle, button, padding int) image.Rectangle {
	if r.Dx() < button+2*padding || r.Dy() < button+2*padding {
		return image.Rectangle{}
	}
	box := image.Rect(r.Max.X-button-padding, r.Min.Y+padding, r.Max.X-padding, r.Min.Y+padding+button)
	for range controls {
		y := box.Min.Y
		for _, c := range controls {
			if !c.Empty() && box.Overlaps(c.Inset(-padding)) {
				y = max(y, c.Max.Y+padding)
			}
		}
		if y == box.Min.Y {
			break
		}
		box = box.Add(image.Pt(0, y-box.Min.Y))
	}
	if box.Max.Y+padding > r.Max.Y {
		return image.Rectangle{}
	}
	return box
}

// drawPageNoteMark draws a sticky note with one folded corner. It is only
// used in the PDF page overlay; the command and menu icons remain unchanged.
func drawPageNoteMark(gtx C, size int, ink color.NRGBA) {
	scale := float32(size) / 16
	point := func(x, y float32) f32.Point { return f32.Pt(x*scale, y*scale) }
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(point(2, 2))
	path.LineTo(point(14, 2))
	path.LineTo(point(14, 9))
	path.LineTo(point(9, 14))
	path.LineTo(point(2, 14))
	path.Close()
	path.MoveTo(point(9, 14))
	path.LineTo(point(9, 9))
	path.LineTo(point(14, 9))
	paint.FillShape(gtx.Ops, ink, clip.Stroke{Path: path.End(), Width: 1.4 * scale}.Op())
}

func (a *App) pdfPageNoteIcons(gtx C) {
	if !touchUI || a.pageNotesParent != nil || a.focus || a.showMenu || a.settingsUI.over || a.paletteUI.on || a.tourUI.on ||
		a.showSetup || a.showPages || a.findUI.on || a.pdfSticky.show || a.cv.ZoomWindowOn() {
		return
	}
	s := &a.pageNotes
	s.frame++
	controls := [4]image.Rectangle{a.lastDock, a.tourUI.actions, a.tourUI.zoom, a.tourUI.menu}
	a.cv.VisitVisiblePDFPageTops(func(p *document.Page, r image.Rectangle) {
		button := gtx.Dp(40)
		box := pageNoteRect(r, controls[:], button, gtx.Dp(3))
		if box.Empty() {
			return
		}
		b := s.icons[p]
		if b == nil {
			b = &pageNoteButton{}
			if s.icons == nil {
				s.icons = make(map[*document.Page]*pageNoteButton)
			}
			s.icons[p] = b
		}
		b.seen = s.frame
		if b.click.Clicked(gtx) {
			a.openPDFPageNotes(p)
		}
		defer op.Offset(box.Min).Push(gtx.Ops).Pop()
		r0 := image.Rectangle{Max: box.Size()}
		local := gtx
		local.Constraints = layout.Exact(r0.Size())
		b.click.Layout(local, func(gtx C) D {
			semantic.DescriptionOp("Open page notes").Add(gtx.Ops)
			// A small mark with a larger touch target and no idle easing.
			inner := r0.Inset(gtx.Dp(9))
			bg, fg := cSurface, cText
			if a.pageNotesActive() && s.source == p.Background.PDFPath && s.page == p.Background.PDFPage+1 {
				bg, fg = cAccent, cWhite
			}
			paint.FillShape(gtx.Ops, bg, clip.UniformRRect(inner, gtx.Dp(6)).Op(gtx.Ops))
			defer op.Offset(inner.Min.Add(image.Pt(gtx.Dp(3), gtx.Dp(3)))).Push(gtx.Ops).Pop()
			drawPageNoteMark(gtx, max(1, inner.Dx()-gtx.Dp(6)), fg)
			return D{Size: r0.Size()}
		})
	})
	for p, b := range s.icons {
		if b.seen != s.frame {
			delete(s.icons, p)
		}
	}
}

func (a *App) openPDFPageNotes(p *document.Page) { a.openPDFPageNotesThen(p, nil) }

func (a *App) openPDFPageNotesThen(p *document.Page, then func(*App)) {
	if p == nil || p.Background.Type != "pdf" || p.Background.PDFPath == "" || a.pageNotes.opening {
		return
	}
	if a.pane != nil && !a.pageNotesActive() || a.isPane {
		a.notify("Close Split View first to open page notes.")
		return
	}
	// Save the previous editor before any document can be swapped.
	if a.pageNotesActive() && !a.flushPageNotes() {
		return
	}
	s := &a.pageNotes
	s.opening = true
	a.notify("Opening page notes…")
	s.request++
	request := s.request
	source, page, owner := p.Background.PDFPath, p.Background.PDFPage, a.doc
	cached := s.fingerprints[source]
	a.async(func() func() {
		f, err := fingerprintPageNotes(source, cached)
		var d *document.Document
		var path string
		if err == nil {
			path, err = pdfPageNotesFile(f, page)
		}
		if err == nil {
			d, err = readPDFPageNotes(path)
		}
		return func() {
			if s.request != request {
				return
			}
			s.opening = false
			if owner != a.doc || a.home || a.pane != nil && !a.pageNotesActive() {
				return
			}
			if err != nil {
				a.notify("Couldn't open the notes for this PDF page.")
				return
			}
			if s.fingerprints == nil {
				s.fingerprints = make(map[string]pdfPageNoteFingerprint)
			}
			s.fingerprints[source] = f
			if a.toast == "Opening page notes…" {
				a.toast = ""
			}
			// Existing side pane may still have been edited during I/O.
			if a.pageNotesActive() && !a.flushPageNotes() {
				return
			}
			// Clicking the same page again must preserve its most recent text.
			if a.pageNotesActive() && a.pane.path == path {
				a.paneActive, s.narrowWriting = true, true
				if then != nil {
					then(a.pane)
				}
				return
			}
			q := newApp(a.w, a.th, a.exp, a.in, a.opts)
			q.isPane = true
			q.pageNotesParent = a
			q.home = false
			q.setDocument(d, path)
			a.pane, a.paneActive = q, true
			s.page, s.source, s.narrowWriting = page+1, source, true
			if then != nil {
				then(q)
			}
			a.redraw()
		}
	})
}

func (a *App) flushPageNotes() bool {
	if !a.pageNotesActive() {
		return true
	}
	q := a.pane
	if !q.saveNotebookForClose() {
		a.notify("Page notes couldn't be saved. They are still open. " + q.toast)
		return false
	}
	return true
}

func (a *App) closePageNotes() bool {
	if !a.flushPageNotes() {
		return false
	}
	s := &a.pageNotes
	if s.opening {
		s.request++
		s.opening = false
		if a.toast == "Opening page notes…" {
			a.toast = ""
		}
	}
	if a.pageNotesActive() {
		a.pane, a.paneActive = nil, false
		s.hovered = false
		a.showPages, a.showMenu = false, false
	}
	return true
}

// Layout remains the native notebook canvas on both sides. A shallow header
// is outside the canvases, so close, paper settings and narrow-mode controls
// cannot overlap pen tools or receive document gestures.
func (a *App) layoutPDFPageNotes(gtx C) {
	s, q := &a.pageNotes, a.pane
	sz := gtx.Constraints.Max
	wide := splitWide(gtx)
	a.updatePageMargin(gtx, wide)
	if s.close.Clicked(gtx) {
		q.drainCloseDraft(gtx)
		if a.closePageNotes() {
			gtx.Execute(key.FocusCmd{})
			a.layoutWindow(gtx)
			return
		}
	}
	wasRight := a.paneActive
	a.updateSplitPaneFromTouches(gtx)
	a.updateSplitTabs(gtx, wide, true)
	if !wide || a.paneActive != wasRight {
		s.hovered = false
	}
	s.updateReaderHover(gtx, wide && !a.cfg.TabletLayout.Locked && !a.showMenu && !q.showMenu && !a.showPages && !q.showPages && !a.settingsUI.over && !q.settingsUI.over, a)
	reader := a.studyReaderTarget()
	if s.readerPages.Clicked(gtx) {
		reader.showPages = !reader.showPages
		if reader.showPages {
			reader.showMenu, reader.showSetup, reader.stickerUI.on = false, false, false
		}
	}
	if s.readerMore.Clicked(gtx) {
		reader.showPages = false
		reader.showMenu = !reader.showMenu
	}
	if s.paper.Clicked(gtx) && a.selectSplitTab(gtx, true, wide, true) {
		q.showMenu = false
		q.showSetup = !q.showSetup
	}
	s.narrowWriting = a.paneActive
	head := splitTabsHeight(gtx)
	if head > 0 {
		head = gtx.Dp(44)
	}
	s.readerAnchor, s.readerMoreAnchor = image.Rectangle{}, image.Rectangle{}
	a.splitTabsHeader(gtx, head, true)
	if !a.pageNotesActive() {
		a.layoutWindow(gtx)
		return
	}
	defer a.tabletLibrarySwitcher(gtx, head)
	a.inSplit, q.inSplit = true, true
	a.configurePenDockSplit(q, !wide)
	if wide {
		defer a.settleSplitPenDock(gtx, q)
	}
	a.keysOff, q.keysOff = a.paneActive, !a.paneActive
	draw := func(rect image.Rectangle, tag *int, app *App) {
		app.tabletRadialSetBounds(rect)
		defer op.Offset(rect.Min).Push(gtx.Ops).Pop()
		defer clip.Rect{Max: rect.Size()}.Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Exact(rect.Size())
		if app == q && q.pageNoteFitWidth != rect.Dx() {
			// Follow pane width while using the default fit; an explicit
			// user zoom is not overridden by rotation or the narrow toggle.
			auto := q.pageNoteFitWidth == 0 || abs(q.cv.Zoom-q.pageNoteFitPrev) < 0.001
			ppd := g.Metric.PxPerDp * 100 / float32(max(1, uiScale))
			if auto && ppd > 0 {
				p := q.doc.Pages[q.cv.Current()]
				fit := min(1.25, max(.12, (float32(rect.Dx())-64*ppd)/(ppd*p.Width)))
				q.cv.Zoom, q.pageNoteFitPrev = fit, fit
			}
			q.pageNoteFitWidth = rect.Dx()
		}
		app.layout(g)
		if wide {
			s.readerHoverTarget(g, app == q)
		}
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, tag)
		pass.Pop()
	}
	if !wide {
		body := image.Rect(0, head, sz.X, sz.Y)
		if s.narrowWriting {
			a.paneActive = true
			q.keysOff = false
			draw(body, rightSide, q)
		} else {
			a.paneActive = false
			a.keysOff = false
			draw(body, leftSide, a)
		}
		a.drawStudyPages(gtx, image.Pt(0, head), image.Pt(0, head))
		a.drawStudyReaderTooltip(gtx)
		return
	}
	left, gutter := pageMarginGeometry(gtx, s.margin)
	draw(image.Rect(0, head, left, sz.Y), leftSide, a)
	draw(image.Rect(left+gutter, head, sz.X, sz.Y), rightSide, q)
	if gutter > 0 {
		a.drawPageMarginHandle(gtx, image.Rect(left, head, left+gutter, sz.Y))
	}
	a.drawStudyPages(gtx, image.Pt(0, head), image.Pt(left+gutter, head))
	a.drawStudyReaderTooltip(gtx)
}

func (s *pdfPageNotesState) updateReaderHover(gtx C, enabled bool, a *App) {
	for _, t := range []*struct{ side bool }{&s.hoverLeft, &s.hoverRight} {
		for {
			v, ok := gtx.Event(pointer.Filter{Target: t, Kinds: pointer.Enter | pointer.Move})
			if !ok {
				break
			}
			e := v.(pointer.Event)
			right := t == &s.hoverRight
			pane := a
			if right {
				pane = a.pane
			}
			// Keep the last hovered pane while moving into the shared header.
			// No writing focus or document position changes on hover.
			if enabled && e.Source == pointer.Mouse && e.Buttons == 0 && !image.Pt(int(e.Position.X), int(e.Position.Y)).In(pane.tourUI.zoom) {
				s.hovered, s.hoverRightSide = true, right
			}
		}
	}
}

func (s *pdfPageNotesState) readerHoverTarget(gtx C, right bool) {
	t := &s.hoverLeft
	if right {
		t = &s.hoverRight
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, t)
}

func (a *App) studyReaderTarget() *App {
	if !a.pageNotesActive() {
		return a
	}
	s, q := &a.pageNotes, a.pane
	// Keep buttons routed to their open popup until it closes.
	if a.showPages || a.showMenu {
		return a
	}
	if q.showPages || q.showMenu {
		return q
	}
	right := a.paneActive
	if s.hovered && !a.cfg.TabletLayout.Locked {
		right = s.hoverRightSide
	}
	if right {
		return q
	}
	return a
}

func (a *App) studyReaderRoot() *App {
	if a.pageNotesParent != nil {
		return a.pageNotesParent
	}
	if a.pageNotesActive() {
		return a
	}
	return nil
}

func (a *App) drawStudyPages(gtx C, left, right image.Point) {
	if !touchUI {
		return
	}
	reader := a.studyReaderTarget()
	for _, peer := range []*App{a, a.pane} {
		anchor := image.Rectangle{}
		if peer == reader {
			anchor = a.pageNotes.readerAnchor
		}
		peer.pagesPopup.anchor = anchor
		dock := peer.penDockRailRect()
		if !dock.Empty() {
			if peer == a {
				dock = dock.Add(left)
			} else {
				dock = dock.Add(right)
			}
		}
		peer.tabletPagesPopup(gtx, dock)
	}
}

func (a *App) drawStudyReaderTooltip(gtx C) {
	s := &a.pageNotes
	peer := a.studyReaderTarget()
	if !s.readerMore.Hovered() || s.readerMoreAnchor.Empty() || peer.showMenu || peer.showPages {
		return
	}
	g := gtx
	g.Constraints.Min = image.Point{}
	g.Constraints.Max.X = min(g.Dp(184), g.Constraints.Max.X-2*g.Dp(8))
	if g.Constraints.Max.X <= 0 {
		return
	}
	b := recordWidget(g, func(g C) D {
		return layout.Inset{Top: 5, Bottom: 5, Left: 8, Right: 8}.Layout(g, func(g C) D {
			return a.text(g, "More reader actions", cText, 12)
		})
	})
	edge := gtx.Dp(8)
	x := min(max(edge, s.readerMoreAnchor.Min.X+(s.readerMoreAnchor.Dx()-b.dims.Size.X)/2),
		gtx.Constraints.Max.X-edge-b.dims.Size.X)
	y := s.readerMoreAnchor.Max.Y + gtx.Dp(4)
	if x < edge || y+b.dims.Size.Y > gtx.Constraints.Max.Y-edge {
		return
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: b.dims.Size}, gtx.Dp(6)).Op(gtx.Ops))
	b.call.Add(gtx.Ops)
}

func (a *App) pageNoteAutosaveDelay() time.Duration {
	return 1200 * time.Millisecond
}

func (a *App) pageNoteAutosave(gtx C) {
	text := ""
	if a.cv.Editing() {
		text = a.cv.Editor().Text()
	}
	if text != a.pageNoteDraft || a.doc.Edits != a.pageNoteObserved {
		a.pageNoteDraft, a.pageNoteObserved = text, a.doc.Edits
		a.pageNoteSeenAt = gtx.Now.Add(a.pageNoteAutosaveDelay())
	}
	if a.pageNoteSeenAt.IsZero() {
		return
	}
	if gtx.Now.Before(a.pageNoteSeenAt) {
		gtx.Execute(op.InvalidateCmd{At: a.pageNoteSeenAt})
		return
	}
	if a.saving[a.savePath()] {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(200 * time.Millisecond)})
		return
	}
	a.pageNoteSeenAt = time.Time{}
	if a.doc.Dirty || a.cv.Editing() {
		a.doSave(false, true)
	}
}

// Capture an already-received IME draft when the tablet is backgrounded,
// without clearing its editor. An immediate OS kill before delivery cannot
// guarantee saving the final input.
func (a *App) suspendPageNotes() {
	a.clearPDFStickyHover()
	if a.pane != nil {
		a.pane.clearPDFStickyHover()
	}
	if !a.pageNotesActive() {
		return
	}
	p := a.pane
	if !p.doc.Dirty && !p.cv.Editing() {
		return
	}
	snapshot := p.doc.Snapshot()
	hasDraft := p.cv.CopyTextDraft(snapshot)
	if !hasDraft && !p.doc.Dirty {
		return
	}
	path := p.savePath()
	err := reserveNotebookSave(path)(snapshot)
	if err != errSaveSuperseded {
		p.savedUpTo(path, err, "", snapshot.Edits)
	}
}
