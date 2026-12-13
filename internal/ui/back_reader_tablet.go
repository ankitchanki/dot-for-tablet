//go:build android || tabletpreview

package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
)

// A frame is recorded once into paint ops while the user slides their finger.
// No second reader is opened, no PDF is loaded, and no shared Home input or
// folder state is modified. The ops are discarded on cancellation or commit.
type readerBackPreviewState struct {
	route, paintedRoute  backRoute
	progress             float32
	drawing              bool
	size                 image.Point
	metric               unit.Metric
	doc                  *document.Document
	path                 string
	below, above         op.Ops
	belowCall, aboveCall op.CallOp
}

func (s *readerBackPreviewState) reset() {
	if s.route != backSystem || s.paintedRoute != backSystem {
		*s = readerBackPreviewState{}
	}
}

func (a *App) readerBackDrawing() bool { return a.readerBack.drawing }

func (a *App) readerBackEligible() bool {
	return touchUI && !a.home && !a.isPane && a.pane == nil && a.doc != nil &&
		a.cv != nil && !a.cv.Editing() && !a.cv.InputActive() && !a.cv.Cropping() &&
		!a.cv.ZoomWindowOn() && !a.cv.Picking() && !a.homeUI.saving && a.loading == "" &&
		!a.settingsUI.over && !a.showHelp && !a.stickerUI.on && !a.findUI.on &&
		!a.pdfSticky.show && !a.librarySwitch.opened && !a.paletteUI.on &&
		!a.exportUI.on && !a.linkUI.on && !a.featureGuide.open && !a.penDock.guide &&
		a.recall.mode == recallOff && !a.tourUI.on
}

func (a *App) drawReaderBackPreview(g C) bool {
	s := &a.readerBack
	if s.progress == 0 || s.route != a.backDestination() {
		s.reset()
		return false
	}
	size := g.Constraints.Max
	if s.paintedRoute != s.route || s.doc != a.doc || s.path != a.path || s.size != size || s.metric != g.Metric {
		s.size, s.metric, s.paintedRoute, s.doc, s.path = size, g.Metric, s.route, a.doc, a.path
		makeScene := func(ops *op.Ops, draw func(C)) op.CallOp {
			ops.Reset()
			d := g.Disabled()
			d.Ops = ops
			rec := op.Record(ops)
			draw(d)
			return rec.Stop()
		}
		s.drawing = true
		if s.route == backReaderLibrary {
			s.belowCall = makeScene(&s.below, a.drawReaderLibraryBackdrop)
		} else {
			s.belowCall = makeScene(&s.below, func(d C) {
				pages, menu, setup, style := a.showPages, a.showMenu, a.showSetup, a.showStyle
				a.showPages, a.showMenu, a.showSetup, a.showStyle = false, false, false, false
				defer func() { a.showPages, a.showMenu, a.showSetup, a.showStyle = pages, menu, setup, style }()
				a.drawReaderBackScene(d)
			})
		}
		s.aboveCall = makeScene(&s.above, a.drawReaderBackScene)
		s.drawing = false
	}
	defer clip.Rect{Max: size}.Push(g.Ops).Pop()
	s.belowCall.Add(g.Ops)
	if s.route == backReaderPopover {
		// Real reader beneath the original popover. Fade only the old scene.
		fade := paint.PushOpacity(g.Ops, 1-abs(s.progress))
		s.aboveCall.Add(g.Ops)
		fade.Pop()
	} else {
		x := int(float32(size.X) * s.progress * .65)
		reveal := image.Rectangle{Max: size}
		if x < 0 {
			reveal.Min.X = size.X + x
		} else {
			reveal.Max.X = x
		}
		paint.FillShape(g.Ops, color.NRGBA{A: uint8(32 * (1 - abs(s.progress)))}, clip.Rect(reveal).Op())
		shift := offset(g, x, 0)
		s.aboveCall.Add(g.Ops)
		shift.Pop()
	}
	// No touch can select a preview card, draw, or press a moving toolbar.
	drainBlocker(g)
	block(g, image.Rectangle{Max: size}, 0)
	return true
}

func (a *App) drawReaderBackScene(g C) {
	defer clip.Rect{Max: g.Constraints.Max}.Push(g.Ops).Pop()
	paint.Fill(g.Ops, canvas.DeskColor)
	a.canvasArea(g)
	if a.showMenu {
		a.menu(g)
	}
}

// Render the same Library components using an input-free view model, not a
// screenshot. Clone only view metadata; immutable thumbnail paint operations
// can be reused without touching live clickables, scrolling or background work.
func (a *App) drawReaderLibraryBackdrop(g C) {
	h := &a.homeUI
	p := &App{cfg: a.cfg, th: a.th, doc: a.doc, path: a.path, home: true}
	q := &p.homeUI
	q.geo = make(map[string]image.Rectangle)
	q.dir, q.byName = h.dir, h.byName
	q.reference.compact, q.reference.notebooks, q.reference.folderBrowse = h.reference.compact, h.reference.notebooks, h.reference.folderBrowse
	q.reference.active = libraryReferenceLayout(g)
	q.reference.categories, q.reference.format = h.reference.categories, h.reference.format
	q.dateGroups.mode, q.dateGroups.filter = h.dateGroups.mode, h.dateGroups.filter
	q.folderTools.filter, q.fileKinds.filter, q.fileKinds.cached = h.folderTools.filter, h.fileKinds.filter, h.fileKinds.cached
	q.list.Axis, q.list.Position = layout.Vertical, h.list.Position
	q.search.SingleLine = true
	q.search.SetText(h.search.Text())
	clone := make(map[*noteInfo]*noteInfo, len(h.all))
	copyNotes := func(src []*noteInfo) []*noteInfo {
		dest := make([]*noteInfo, 0, len(src))
		for _, n := range src {
			if clone[n] == nil {
				clone[n] = &noteInfo{path: n.path, name: n.name, mod: n.mod, pages: n.pages, pdf: n.pdf,
					thumb: n.thumb, thumbSize: n.thumbSize, loaded: true, failed: n.failed}
			}
			dest = append(dest, clone[n])
		}
		return dest
	}
	q.notes, q.all = copyNotes(h.notes), copyNotes(h.all)
	for _, f := range h.folders {
		q.folders = append(q.folders, &folderInfo{path: f.path, name: f.name, notes: f.notes, subs: f.subs, mod: f.mod})
	}
	query := strings.ToLower(strings.TrimSpace(q.search.Text()))
	shown, pinned := p.notesToShow(query)
	q.pinned = pinned
	paint.Fill(g.Ops, homeBG)
	if q.reference.active {
		p.tabletLibraryReferenceView(g, shown, query)
		return
	}
	nav := recordWidget(g, p.tabletHomeNav)
	nav.call.Add(g.Ops)
	y := nav.dims.Size.Y
	defer offset(g, 0, y).Pop()
	g.Constraints = layout.Exact(image.Pt(g.Constraints.Max.X, max(0, g.Constraints.Max.Y-y)))
	p.homeMain(g, shown, query, true)
}
