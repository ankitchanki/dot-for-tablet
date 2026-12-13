//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/ink"
	stylus "dot/internal/input"
	"dot/internal/settings"
)

type dockFrameHarness struct {
	a    *App
	r    input.Router
	ops  op.Ops
	now  time.Time
	size image.Point
}

func testCrescentHarness(t *testing.T) *dockFrameHarness {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newKeyApp(t, document.New()).App
	a.cfg.PenDock = true
	h := &dockFrameHarness{a: a, size: image.Pt(900, 800), now: time.Now()}
	h.frame()
	return h
}

func (h *dockFrameHarness) frame() {
	h.now = h.now.Add(18 * time.Millisecond)
	h.ops.Reset()
	g := layout.Context{Now: h.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(h.size), Ops: &h.ops, Source: h.r.Source()}
	drainBlocker(g)
	h.a.handleClicks(g)
	h.a.canvasArea(g)
	h.r.Frame(&h.ops)
}
func (h *dockFrameHarness) send(k pointer.Kind, src pointer.Source, p image.Point) {
	var buttons pointer.Buttons
	if src == pointer.Mouse && k != pointer.Release {
		buttons = pointer.ButtonPrimary
	}
	h.r.Queue(pointer.Event{Kind: k, Source: src, Buttons: buttons, PointerID: 1, Position: f32.Pt(float32(p.X), float32(p.Y)), Time: time.Duration(h.now.UnixNano())})
	h.frame()
}
func (h *dockFrameHarness) tap(p image.Point) {
	h.send(pointer.Press, pointer.Touch, p)
	h.send(pointer.Release, pointer.Touch, p)
	h.frame()
}
func (h *dockFrameHarness) swipe(p, q image.Point, src pointer.Source) {
	h.send(pointer.Press, src, p)
	h.send(pointer.Move, src, p.Add(q.Sub(p).Div(2)))
	h.send(pointer.Move, src, q)
	h.send(pointer.Release, src, q)
	h.frame()
}
func (h *dockFrameHarness) railAction(i int) {
	r := h.a.penDock.railRect
	h.tap(image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+4+22+44*i))
}
func dockHit(s *dockArcInput, choice int) (image.Point, bool) {
	for _, hit := range s.hits[:s.n] {
		if hit.choice == choice {
			return hit.rect.Min.Add(hit.rect.Size().Div(2)), true
		}
	}
	return image.Point{}, false
}
func (h *dockFrameHarness) choose(t *testing.T, layer int, choice int) {
	t.Helper()
	p, ok := dockHit(&h.a.penDock.wheel.arcs[layer], choice)
	if !ok {
		t.Fatalf("arc %d missing choice %d", layer, choice)
	}
	h.tap(p)
}
func (h *dockFrameHarness) proof(t *testing.T, name string) {
	dest := os.Getenv("PENDOCK_QA")
	if dest == "" {
		return
	}
	t.Helper()
	w, e := headless.NewWindow(h.size.X, h.size.Y)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Release()
	if e = w.Frame(&h.ops); e != nil {
		t.Fatal(e)
	}
	img := image.NewRGBA(image.Rectangle{Max: h.size})
	if e = w.Screenshot(img); e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(dest, 0700); e != nil {
		t.Fatal(e)
	}
	f, e := os.Create(filepath.Join(dest, name+".png"))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = png.Encode(f, img); e != nil {
		t.Fatal(e)
	}
}
func TestPenDockCrescentMirrorsAndGripPersists(t *testing.T) {
	h := testCrescentHarness(t)
	a := h.a
	at := func(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }
	p := &a.penDock
	if p.railRect.Min.X != 0 || p.gripRect.Empty() {
		t.Fatal("expected flush left rail and separate grip hit region")
	}
	if !a.penDockWorkspace(layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(h.size)}) {
		t.Fatal("reader should use its compact toolbar with PenDock")
	}
	h.railAction(dockPen)
	w := &p.wheel
	if !w.open || w.card.Min.X != 0 || w.pivot.X != 0 || w.arcs[1].n != 0 || w.tab != dockWheelNone {
		t.Fatalf("expected edge-anchored single initial arc: %+v", w.card)
	}
	h.proof(t, "pendock-left-primary")
	selected := a.cv.PenStyle
	h.choose(t, 0, int(ink.Ballpoint))
	if a.cv.PenStyle == selected || !w.open || !w.picked || w.arcs[2].n != 0 {
		t.Fatal("native pen did not switch nib and show only pen settings")
	}
	h.proof(t, "pendock-left-nib")
	h.choose(t, 1, 0) // Width.
	before := a.cv.PenWidth
	h.choose(t, 2, dockWidthUp)
	if want := dockStepWidth(w.widths(), before, 1); a.cv.PenWidth != want {
		t.Fatalf("got %g, want %g", a.cv.PenWidth, want)
	}
	h.choose(t, 2, dockWidthDown)
	if a.cv.PenWidth >= before+.01 {
		t.Fatal("minus did not decrement width")
	}
	h.choose(t, 1, 2)
	h.choose(t, 2, 2)
	chosen := dockColorKey(a.cv.PenColor)
	h.choose(t, 2, dockStarColor)
	if len(a.cfg.PenDockColorPins) != 1 || a.cfg.PenDockColorPins[0] != chosen || len(settings.Load().PenDockColorPins) != 1 {
		t.Fatal("selected color must be pinned in Recent and persisted")
	}
	var options [96]dockWheelOption
	n := a.dockPalette(w, &options)
	if n < 30 || !options[0].starred || dockColorKey(options[0].swatch) != chosen {
		t.Fatal("expanded palette and pinned order do not match")
	}
	h.proof(t, "pendock-left-pins")
	h.choose(t, 1, 3)
	h.choose(t, 2, dockSavePreset)
	if len(settings.Load().PenFavs) != 1 || settings.Load().PenFavs[0].Color != chosen {
		t.Fatal("writing preset did not use existing saved favorites")
	}
	h.railAction(dockPen)
	grip := at(p.gripRect)
	h.swipe(grip, image.Pt(h.size.X-40, grip.Y+25), pointer.Touch)
	if p.railRect.Max.X != h.size.X || a.cfg.PenDockEdge != "right" || settings.Load().PenDockEdge != "right" || a.doc.Dirty {
		t.Fatal("grip must place flush and persist edge without ink")
	}
	h.railAction(dockHighlight)
	h.railAction(dockHighlight)
	if !w.open || !w.high || w.pivot.X != h.size.X {
		t.Fatal("right highlighter wheel must open inward from viewport edge")
	}
	h.choose(t, 0, dockWheelNib)
	h.proof(t, "pendock-right-highlighter")
	h.choose(t, 1, 0)
	if a.cv.HighlightSnap || a.cv.SnapHoldEnabled() || !a.cv.SnapShapes {
		t.Fatal("Freehand must turn off only the highlighter's snap")
	}
	h.choose(t, 1, 1)
	if a.cv.HighlightSnap || !a.cv.SnapHoldEnabled() {
		t.Fatal("Hold straight should use the native draw-and-hold engine")
	}
	h.choose(t, 1, 2)
	if !a.cv.HighlightSnap || a.cv.SnapHoldEnabled() {
		t.Fatal("Text snap should use the native text-fitting engine")
	}
}

func TestPenDockCrescentContinuouslyRotatesDuringDrag(t *testing.T) {
	h := testCrescentHarness(t)
	h.railAction(dockPen)
	w := &h.a.penDock.wheel
	h.choose(t, 0, int(ink.Ballpoint))
	h.choose(t, 1, 2)
	s := &w.arcs[2]
	before := h.a.cv.PenColor
	p, ok := dockHit(s, 1)
	if !ok {
		t.Fatal("missing anchor swatch")
	}
	h.send(pointer.Press, pointer.Touch, p)
	h.send(pointer.Move, pointer.Touch, p.Add(image.Pt(0, -19)))
	dst, ok := dockHit(s, 1)
	if !ok || dst == p || s.offset == math.Round(s.offset) || s.offset == 0 || h.a.cv.PenColor != before {
		t.Fatalf("arcs must continuously rotate under the hand without selecting; old %v new %v, offset %g", p, dst, s.offset)
	}
	h.send(pointer.Move, pointer.Touch, p.Add(image.Pt(0, -85)))
	h.send(pointer.Release, pointer.Touch, p.Add(image.Pt(0, -85)))
	if s.offset == 0 || h.a.cv.PenColor != before || h.a.doc.Dirty {
		t.Fatal("rotating changed canvas/selection unexpectedly")
	}
}

type fakeDockPen struct{ hardware bool }

func (*fakeDockPen) Attach(app.ViewEvent) {}
func (*fakeDockPen) Name() string         { return "synthetic test stylus" }
func (p *fakeDockPen) At(t time.Duration) (stylus.Reading, bool) {
	return stylus.Reading{Pressure: .56, T: t}, p.hardware
}

func TestPenDockFollowRealStrokeOnly(t *testing.T) {
	h := testCrescentHarness(t)
	a := h.a
	p := &a.penDock
	pn := &fakeDockPen{}
	a.cv.Input = stylus.NewProviderFor(pn)
	a.cv.OnStylusStroke = a.penDockFollowStroke
	a.cfg.PenDockFollow = true
	a.cv.SetTool(canvas.Pen)
	start, end := image.Pt(625, 200), image.Pt(667, 215)
	h.send(pointer.Move, pointer.Mouse, start) // hover
	for range 3 {
		h.swipe(start, end, pointer.Touch)
	}
	for range 3 {
		h.swipe(start, end, pointer.Mouse)
	}
	if p.followState.strokes != 0 || p.railRect.Min.X > 450 {
		t.Fatal("finger, hover and fake pressure must not move dock")
	}
	pn.hardware = true
	for range 2 {
		h.swipe(start, end, pointer.Mouse)
	}
	if p.railRect.Min.X > 450 {
		t.Fatal("follow must wait for consistent side")
	}
	h.swipe(image.Pt(425, 200), image.Pt(470, 215), pointer.Mouse)
	if p.followState.strokes != 0 {
		t.Fatal("centre stroke did not reset candidate")
	}
	for range 2 {
		h.swipe(start, end, pointer.Mouse)
	}
	h.send(pointer.Press, pointer.Mouse, start)
	h.send(pointer.Move, pointer.Mouse, end)
	if p.railRect.Min.X > 450 {
		t.Fatal("dock moved midstroke")
	}
	h.send(pointer.Release, pointer.Mouse, end)
	if p.railRect.Min.X < 450 || a.cfg.PenDockEdge != "" {
		t.Fatal("hardware stroke should move dock without replacing saved manual edge")
	}
	grip := p.gripRect.Min.Add(p.gripRect.Size().Div(2))
	h.swipe(grip, image.Pt(69, grip.Y), pointer.Touch)
	if a.cfg.PenDockFollow || settings.Load().PenDockFollow || p.railRect.Min.X > 450 {
		t.Fatal("manual override should turn off follow and persist placement")
	}
}

func TestPenDockCrescentHitsOnlyOccupiedArea(t *testing.T) {
	h := testCrescentHarness(t)
	a := h.a
	h.railAction(dockPen)
	w := &a.penDock.wheel
	if !w.open {
		t.Fatal("wheel didn't open")
	}
	p, ok := dockHit(&w.arcs[0], int(a.cv.PenStyle))
	if !ok {
		t.Fatal("missing nib icon")
	}
	h.swipe(p, p.Sub(image.Pt(0, 35)), pointer.Mouse)
	if a.doc.Dirty {
		t.Fatal("a stylus drag leaked through the solid crescent")
	}
	// The card's upper-right corner is ordinary paper.
	c := image.Pt(w.card.Max.X-8, w.card.Min.Y+10)
	h.swipe(c, c.Add(image.Pt(-12, 0)), pointer.Mouse)
	if !a.doc.Dirty {
		t.Fatal("transparent corner is stealing ink gestures")
	}
}

// Test the same circle at the canvas edge after Android's system inset
// translation, through Gio's normal router. Proof is a real UI render
// with a synthetic local PDF, not a mockup.
func TestPenDockCrescentOnPDFWithInsets(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	pdfSource := document.New()
	p := pdfSource.Pages[0]
	items := &p.TopLayer().Items
	*items = append(*items, document.NewText(f32.Pt(58, 82), 24, document.Black, "National Parks and Wildlife"))
	for i, s := range []string{"Conservation and protected areas", "Compare protection objectives and legal designations.", "Revision cue: recheck the authority and date.", "Use the page notes to save your own examples."} {
		*items = append(*items, document.NewText(f32.Pt(58, float32(145+i*38)), 14, document.Black, s))
	}
	var b bytes.Buffer
	if err := export.PDF(&b, pdfSource); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "study.pdf")
	if err := os.WriteFile(f, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	d := document.NewPDFDocument(f, [][2]float32{{p.Width, p.Height}})
	a := newKeyApp(t, d).App
	a.cfg.PenDock = true
	canvas.RenderPDFNow(f, 0, 120)
	h := &dockFrameHarness{a: a, size: image.Pt(1200, 900), now: time.Now()}
	in := app.Insets{Left: 14, Top: 22, Right: 32, Bottom: 16}
	onFrame := func() {
		h.now = h.now.Add(16 * time.Millisecond)
		g := app.NewContext(&h.ops, app.FrameEvent{Insets: in, Size: h.size, Now: h.now, Source: h.r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}})
		drainBlocker(g)
		a.handleClicks(g)
		a.canvasArea(g)
		h.r.Frame(g.Ops)
	}
	tap := func(pt image.Point) {
		pt = pt.Add(image.Pt(int(in.Left), int(in.Top)))
		for _, k := range []pointer.Kind{pointer.Press, pointer.Release} {
			h.r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(float32(pt.X), float32(pt.Y))})
			onFrame()
		}
		onFrame()
	}
	onFrame()
	r := a.penDock.railRect
	if r.Min.X != 0 || r.Empty() {
		t.Fatal("rail must meet system-adjusted left edge")
	}
	tap(image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+26))
	w := &a.penDock.wheel
	l, ok := dockHit(&w.arcs[0], int(ink.Ballpoint))
	if !w.open || !ok {
		t.Fatal("offset event didn't reach PenDock's first ring")
	}
	tap(l)
	width, ok := dockHit(&w.arcs[1], 0)
	if !ok {
		t.Fatal("no width control after nib selection")
	}
	tap(width)
	if w.tab != dockWheelSize || w.arcs[2].n < 3 {
		t.Fatal("nested width menu did not receive inset-adjusted event")
	}
	h.proof(t, "pendock-pdf-width")
	if d.Dirty {
		t.Fatal("PenDock controls cannot mark the source PDF")
	}
}

func TestPenDockWidthStepNeverReversesAtBoundaries(t *testing.T) {
	for _, tc := range []struct {
		start, want float32
		step        int
	}{
		{.1, .1, -1}, {.1, .4, 1}, {1.3, 1.2, -1}, {1.3, 1.4, 1}, {20, 20, 1}, {20, 12, -1},
	} {
		if got := dockStepWidth(wheelPenWidths[:], tc.start, tc.step); got != tc.want {
			t.Fatalf("width %g step %d=%g want %g", tc.start, tc.step, got, tc.want)
		}
	}
}

func (h *dockFrameHarness) semanticTap(t *testing.T, description string) {
	t.Helper()
	for _, node := range h.r.AppendSemantics(nil) {
		if node.Desc.Description == description {
			at := node.Desc.Bounds.Min.Add(node.Desc.Bounds.Size().Div(2))
			h.tap(at)
			return
		}
	}
	t.Fatalf("menu does not expose %q", description)
}

func TestPenDockPenHierarchyCustomColorAndProfiles(t *testing.T) {
	h := testCrescentHarness(t)
	a := h.a
	a.cv.SetTool(canvas.Hand)
	h.frame()
	h.railAction(dockPen)
	w := &a.penDock.wheel
	if !w.open || a.cv.Tool != canvas.Pen || w.arcs[0].n == 0 || w.arcs[1].n+w.arcs[2].n != 0 {
		t.Fatal("the first Pen tap must show only nib types")
	}
	for _, hit := range w.arcs[0].hits[:w.arcs[0].n] {
		if hit.choice < 0 || hit.choice >= len(ink.StyleNames) {
			t.Fatal("initial pen arc includes a non-nib choice")
		}
	}
	before := a.cv.PenColor
	width := a.cv.PenWidth
	h.choose(t, 0, int(ink.Ballpoint))
	if a.cv.PenStyle != ink.Ballpoint || w.arcs[1].n != 4 || w.arcs[2].n != 0 {
		t.Fatal("nib tap must open exactly four pen settings, without swatches")
	}
	h.choose(t, 1, 0)
	h.choose(t, 2, dockWidthUp)
	ballWidth := a.cv.PenWidth
	if ballWidth <= width {
		t.Fatal("PenDock width adjustment did not set the selected nib")
	}
	h.choose(t, 1, 1)
	h.choose(t, 2, 0)
	if a.cv.SnapShapes {
		t.Fatal("freehand should turn off shape snapping")
	}
	h.choose(t, 1, 2)
	if w.tab != dockWheelColor || w.arcs[2].n < 4 || w.arcs[1].n != 4 {
		t.Fatal("palette must occupy an independent third ring")
	}
	h.proof(t, "pendock-pen-three-arcs")
	h.choose(t, 2, dockCustomColor)
	if w.picker == nil {
		t.Fatal("color arc lacks a working custom picker")
	}
	h.proof(t, "pendock-custom-picker")
	// Clicking a vivid hue from the default dark pen previews a colored
	// draft; the actual pen remains untouched until Apply.
	h.tap(h.size.Div(2).Add(image.Pt(68, -19)))
	draft := w.picker.Color()
	if draft.R <= draft.G || draft.R <= draft.B || draft.R < 125 || a.cv.PenColor != before {
		t.Fatalf("dark starting color should not block hue preview: %v", draft)
	}
	h.r.Source().Execute(key.FocusCmd{Tag: &w.picker.hex})
	w.picker.hex.SetText("#4C28F0")
	h.semanticTap(t, "Cancel custom color")
	if w.picker != nil || a.cv.PenColor != before || a.doc.Dirty {
		t.Fatal("dismissed custom drafts must not change ink or the document")
	}
	h.choose(t, 2, dockCustomColor)
	h.r.Source().Execute(key.FocusCmd{Tag: &w.picker.hex})
	w.picker.hex.SetText("#4C28F0")
	h.semanticTap(t, "Apply custom color")
	chosen, _ := parseHex("#4C28F0")
	if w.picker != nil || a.cv.PenColor != chosen || len(a.recentColors) == 0 || a.recentColors[0] != chosen {
		t.Fatal("custom color must apply and move to Recent")
	}
	h.choose(t, 0, int(ink.Fountain))
	if a.cv.PenWidth != width || a.cv.PenColor != before || w.arcs[2].n != 0 {
		t.Fatal("switching nibs must restore that nib's profile and dismiss stale details")
	}
	h.choose(t, 0, int(ink.Ballpoint))
	if a.cv.PenWidth != ballWidth || a.cv.PenColor != chosen || a.cv.SnapShapes || a.doc.Dirty {
		t.Fatal("size, pattern and color must be remembered independently per nib")
	}
	if len(settings.Load().PenDockPenProfiles) < 2 {
		t.Fatal("per-nib settings did not persist")
	}
	h.choose(t, 1, 2)
	h.choose(t, 2, dockCustomColor)
	if a.backDestination() != backPenDock {
		t.Fatal("Android Back should dismiss the picker instead of leaving the notebook")
	}
	(backGesture{commit: true}).apply(a, backPenDock)
	if w.picker != nil || !w.open || w.tab != dockWheelColor {
		t.Fatal("Android Back should leave the color arc open after picker dismissal")
	}
}

func TestPenDockPenOptionsFitShortSplitPane(t *testing.T) {
	h := testCrescentHarness(t)
	h.size = image.Pt(335, 270)
	h.frame()
	a := h.a
	a.penDockToggleWheel(false)
	h.frame()
	w := &a.penDock.wheel
	h.choose(t, 0, int(a.cv.PenStyle))
	if !w.picked || w.arcs[1].n != 4 {
		t.Fatalf("first nib blocked in short pane: rail %v wheel %v chosen %v", a.penDock.railRect, w.card, w.picked)
	}
	for _, hit := range w.arcs[1].hits[:w.arcs[1].n] {
		if !hit.rect.In(image.Rectangle{Max: h.size}) {
			t.Fatalf("second arc option clipped at %v", hit.rect)
		}
	}
	h.choose(t, 1, 2)
	h.choose(t, 2, dockCustomColor)
	if w.picker == nil {
		t.Fatal("compact picker did not open")
	}
	h.semanticTap(t, "Cancel custom color")
	if w.picker != nil || a.doc.Dirty {
		t.Fatal("compact picker didn't close cleanly")
	}
}
