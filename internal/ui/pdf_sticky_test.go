//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/pdf"
)

func TestTabletPDFStickyTouchAndNotebookRoundTrip(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	const body = "नई टिप्पणी & <exam> 🌧️\nsecond line"
	var pdfBytes bytes.Buffer
	if err := export.PDF(&pdfBytes, document.New()); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "original.pdf")
	if err := os.WriteFile(path, pdfBytes.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := pdf.PageText(path, 0); err != nil {
		t.Fatal(err)
	}
	doc := document.NewPDFDocument(path, [][2]float32{{595.27559, 841.88976}})
	a := newKeyApp(t, doc).App
	a.cfg.PenDock = true
	var router input.Router
	var ops op.Ops
	now := time.Now()
	frame := func() {
		now = now.Add(16 * time.Millisecond)
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 800)), Source: router.Source()}
		drainBlocker(gtx)
		a.canvasArea(gtx)
		router.Frame(&ops)
	}
	send := func(kind pointer.Kind, x, y float32) {
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 5, Position: f32.Pt(x, y), Time: time.Duration(now.UnixNano())})
		frame()
	}
	tap := func(x, y float32) {
		send(pointer.Press, x, y)
		send(pointer.Release, x, y)
		frame()
	}
	frame()
	// Seven cells in PDF mode; existing six actions retain their order.
	tap(37, 532)
	if !a.pdfSticky.show || len(doc.Pages[0].TopLayer().Items) != 1 {
		t.Fatal("PenDock's add sticky button did not open editor")
	}
	// Exercise the focused application editor via Gio's IME input route.
	for range 10 {
		frame()
	}
	anchor0 := a.pdfSticky.note.Pixels
	x0 := max(12, min(int(anchor0.X)-356-12, 432))
	y0 := max(56, min(int(anchor0.Y), 553))
	tap(float32(x0+88), float32(y0+127))
	router.Queue(key.EditEvent{Text: body})
	frame()
	if a.pdfSticky.editor.Text() != body {
		t.Fatal("IME text did not reach sticky editor")
	}
	original := a.pdfSticky.note
	a.finishPDFSticky(true)
	frame()
	get := func() canvas.PDFSticky {
		var hit canvas.PDFSticky
		a.cv.VisitPDFStickies(func(n canvas.PDFSticky) { hit = n })
		if hit.Item == nil {
			t.Fatal("sticky marker missing")
		}
		return hit
	}
	n := get()
	if n.Item.Text() != body {
		t.Fatal("lost body")
	}
	// Drag begins on the collapsed marker; it must not pan or ink the PDF.
	x, y := n.Pixels.X+10, n.Pixels.Y+10
	at := document.StickyPosition(n.Item, n.Page)
	send(pointer.Press, x, y)
	send(pointer.Move, x+79, y-59)
	send(pointer.Release, x+79, y-59)
	frame()
	moved := get()
	got := document.StickyPosition(moved.Item, moved.Page)
	if got.X <= at.X+5 || got.Y >= at.Y-5 || a.pdfSticky.show || len(doc.Pages[0].TopLayer().Items) != 1 {
		t.Fatalf("drag did not move just the marker: %v -> %v", at, got)
	}
	// Opening the note by touch does not write into or pan the underlying page.
	tap(moved.Pixels.X+10, moved.Pixels.Y+10)
	if !a.pdfSticky.show || a.pdfSticky.editor.Text() != body {
		t.Fatal("tap did not reopen text")
	}
	for range 10 {
		frame()
	}
	// The card fits to the left of this marker. Tap the third colour swatch.
	anchor := a.cv.PDFStickyScreen(a.pdfSticky.note, got)
	card := stickyCardBounds(C{Constraints: layout.Exact(image.Pt(800, 800)), Metric: unit.Metric{PxPerDp: 1}}, anchor, 0)
	cardX, cardY := card.Min.X, card.Min.Y
	tap(float32(cardX+8+2*46+23), float32(cardY+8+36+23))
	colored := a.pdfSticky.note
	if document.StickyColorIndex(colored.Item) != 2 {
		t.Fatal("tap did not select Green")
	}
	a.finishPDFSticky(true)
	if !a.hist.Undo(doc) || document.StickyColorIndex(doc.Pages[0].TopLayer().Items[0].(*document.RawElement)) != 0 {
		t.Fatal("color edit was not undoable")
	}
	if !a.hist.Redo(doc) {
		t.Fatal("no redo")
	}
	if !a.hist.Undo(doc) || !a.hist.Undo(doc) || document.StickyPosition(doc.Pages[0].TopLayer().Items[0].(*document.RawElement), doc.Pages[0]) != at {
		t.Fatal("drag was not one undoable edit")
	}
	if !a.hist.Redo(doc) || !a.hist.Redo(doc) {
		t.Fatal("redo did not restore drag/color")
	}
	var archive bytes.Buffer
	if err := document.SaveDott(&archive, doc, nil); err != nil {
		t.Fatal(err)
	}
	notePath := filepath.Join(dir, "sticky.dott")
	if err := os.WriteFile(notePath, archive.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.openPath(notePath); err != nil {
		t.Fatal(err)
	}
	frame()
	reopened := get()
	if reopened.Item.Text() != body || document.StickyColorIndex(reopened.Item) != 2 || document.StickyPosition(reopened.Item, reopened.Page) != got {
		t.Fatal("reopened .dott did not retain text, color and position")
	}
	if original.Page == reopened.Page {
		t.Fatal("did not replace active document")
	}
}

func TestTabletPDFStickyReducedMotion(t *testing.T) {
	start := time.Now()
	if stickyProgress(start, start, true) != 1 || stickyProgress(start, start, false) != 0 || stickyProgress(start, start.Add(stickyEase), false) != 1 {
		t.Fatal("sticky animation should be bounded and bypassed by Motion Off")
	}
}

func TestTabletStickyCardClearsNotebookBars(t *testing.T) {
	for _, size := range []image.Point{image.Pt(380, 480), image.Pt(1280, 800), image.Pt(620, 380)} {
		gtx := C{Constraints: layout.Exact(size), Metric: unit.Metric{PxPerDp: 1}}
		for _, at := range []f32.Point{f32.Pt(24, 22), f32.Pt(45, 255), f32.Pt(float32(size.X-50), float32(size.Y-22))} {
			rect := stickyCardBounds(gtx, at, 8)
			usable := image.Rect(12, 64, size.X-12, size.Y-64)
			if rect.Empty() || !rect.In(usable) {
				t.Fatalf("sticky at %v: %v outside %v", at, rect, usable)
			}
		}
	}
}

func TestTabletPDFStickyPenHoverAndExactWordAnchor(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	source := document.New()
	p := source.Pages[0]
	p.TopLayer().Items = append(p.TopLayer().Items, document.NewText(f32.Pt(80, 180), 23, document.Black, "Alpha Beta"))
	var data bytes.Buffer
	if err := export.PDF(&data, source); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "words.pdf")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	d := document.NewPDFDocument(path, [][2]float32{{p.Width, p.Height}})
	a := newKeyApp(t, d).App
	a.results = make(chan func(), 8)
	var router input.Router
	var ops op.Ops
	now := time.Now()
	frame := func() {
		a.drainResults()
		now = now.Add(20 * time.Millisecond)
		ops.Reset()
		gtx := C{Ops: &ops, Source: router.Source(), Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 800))}
		a.canvasArea(gtx)
		router.Frame(&ops)
	}
	send := func(kind pointer.Kind, src pointer.Source, id pointer.ID, pt f32.Point, hover bool) {
		router.Queue(pointer.Event{Kind: kind, Source: src, PointerID: id, Position: pt, PenHover: hover})
		frame()
	}
	frame()
	n := a.cv.AddPDFSticky()
	n = a.cv.ReplacePDFSticky(n, document.StickyPosition(n.Item, n.Page), 0, "Remember the wording.")
	frame()
	hit := n.Pixels.Add(f32.Pt(12, 12))
	edits := d.Edits
	send(pointer.Move, pointer.Mouse, 7, hit, false)
	for range 24 {
		frame()
	}
	if a.pdfSticky.hover.Item != nil {
		t.Fatal("mouse hover opened stylus preview")
	}
	send(pointer.Leave, pointer.Mouse, 7, hit, false)
	send(pointer.Move, pointer.Mouse, 7, hit, true)
	if a.pdfSticky.hover.Item != nil {
		t.Fatal("preview opened without dwell")
	}
	for range 24 {
		frame()
	}
	if a.pdfSticky.hover.Item != n.Item || a.pdfSticky.show || d.Edits != edits || router.Source().Focused(&a.pdfSticky.editor) {
		t.Fatal("stylus dwell did not show a non-editing preview")
	}
	send(pointer.Leave, pointer.Mouse, 7, hit, true)
	if a.pdfSticky.hover.Item != nil {
		t.Fatal("hover preview persisted after lifted S Pen left")
	}
	send(pointer.Press, pointer.Touch, 8, hit, false)
	send(pointer.Release, pointer.Touch, 8, hit, false)
	for range 10 {
		frame()
	}
	if !a.pdfSticky.show {
		t.Fatal("tap no longer opens edit mode")
	}
	boxes, _, err := pdf.TextRects(path, 0, [][2]int{{6, 4}})
	if err != nil || len(boxes[0]) != 1 {
		t.Fatal("fixture didn't expose Beta coordinates", err)
	}
	b := boxes[0][0]
	point := a.cv.PDFStickyScreen(n, f32.Pt((b[0]+b[2])/2, (b[1]+b[3])/2))
	a.pdfSticky.anchor.Click()
	frame()
	frame()
	if !a.pdfSticky.anchoring {
		t.Fatal("link control didn't arm an explicit anchor selection")
	}
	send(pointer.Press, pointer.Touch, 9, point, false)
	send(pointer.Release, pointer.Touch, 9, point, false)
	select {
	case result := <-a.results:
		result()
	case <-time.After(5 * time.Second):
		t.Fatal("word lookup didn't return")
	}
	if word, _ := document.StickyWord(a.pdfSticky.note.Item); word != "Beta" {
		t.Fatalf("incorrect exact word: %q", word)
	}
	a.finishPDFSticky(true)
	frame()
	n = canvas.PDFSticky{}
	a.cv.VisitPDFStickies(func(note canvas.PDFSticky) { n = note })
	old := document.StickyPosition(n.Item, n.Page)
	hit = n.Pixels.Add(f32.Pt(11, 11))
	send(pointer.Press, pointer.Touch, 10, hit, false)
	send(pointer.Move, pointer.Touch, 10, hit.Add(f32.Pt(-90, 40)), false)
	send(pointer.Release, pointer.Touch, 10, hit.Add(f32.Pt(-90, 40)), false)
	frame()
	a.cv.VisitPDFStickies(func(note canvas.PDFSticky) { n = note })
	moved := document.StickyPosition(n.Item, n.Page)
	if moved.X >= old.X || moved.Y <= old.Y {
		t.Fatal("anchored note was not independently draggable")
	}
	var archive bytes.Buffer
	if err := document.SaveDott(&archive, d, nil); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "word-anchored.dott")
	if err := os.WriteFile(dest, archive.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := document.OpenFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	item := reopened.Pages[0].TopLayer().Items[0].(*document.RawElement)
	if word, got := document.StickyWord(item); word != "Beta" || got.Min.X <= 80 || item.Text() != "Remember the wording." || document.StickyPosition(item, reopened.Pages[0]) != moved {
		t.Fatalf("round trip lost anchor/position/body: %q %v %q", word, got, item.Text())
	}
}

// Android maps S Pen contact to primary Mouse press and a Mouse release
// without a button flag. Queue that exact sequence through the canvas.
func TestTabletStickyNarrowPenDoneCommitsLatestEdit(t *testing.T) {
	const draft = "latest IME edit"
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var pdfBytes bytes.Buffer
	if err := export.PDF(&pdfBytes, document.New()); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "original.pdf")
	if err := os.WriteFile(path, pdfBytes.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	doc := document.NewPDFDocument(path, [][2]float32{{595.27559, 841.88976}})
	a := newKeyApp(t, doc).App
	a.cfg.PenDock = false
	var router input.Router
	var ops op.Ops
	now := time.Now()
	size := image.Pt(288, 200)
	metric := unit.Metric{PxPerDp: 1, PxPerSp: 1.15}
	frame := func(action func(C)) {
		now = now.Add(16 * time.Millisecond)
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Now: now, Metric: metric, Constraints: layout.Exact(size), Source: router.Source()}
		drainBlocker(gtx)
		a.canvasArea(gtx)
		if action != nil {
			action(gtx)
		}
		router.Frame(&ops)
	}
	frame(a.startPDFSticky)
	for range 12 {
		frame(nil)
	}
	n := a.pdfSticky.note
	anchor := a.cv.PDFStickyScreen(n, document.StickyPosition(n.Item, n.Page))
	card := stickyCardBounds(C{Metric: metric, Constraints: layout.Exact(size)}, anchor, 0)
	if card.Empty() {
		t.Fatalf("landscape note card did not fit: %v", size)
	}
	pen := func(kind pointer.Kind, x, y int, buttons pointer.Buttons) {
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: buttons,
			PointerID: 5, Position: f32.Pt(float32(x), float32(y))})
	}
	editX, editY := card.Min.X+18, card.Min.Y+105
	pen(pointer.Press, editX, editY, pointer.ButtonPrimary)
	frame(nil)
	pen(pointer.Release, editX, editY, 0)
	frame(nil)
	if !router.Source().Focused(&a.pdfSticky.editor) {
		t.Fatal("pen did not focus the sticky editor")
	}
	// Exercise the real Done target at the right edge, not Button.Click().
	doneX, doneY := card.Max.X-8-28, card.Min.Y+8+18
	pen(pointer.Press, doneX, doneY, pointer.ButtonPrimary)
	frame(nil)
	if !a.pdfSticky.done.Pressed() {
		t.Fatal("pen did not reach Done hit box")
	}
	router.Queue(key.EditEvent{Text: draft})
	pen(pointer.Release, doneX, doneY, 0)
	frame(nil)
	if a.pdfSticky.show || a.pdfSticky.anchoring {
		t.Fatal("Done did not close the editor")
	}
	items := doc.Pages[0].TopLayer().Items
	if len(items) != 1 || items[0].(*document.RawElement).Text() != draft {
		t.Fatalf("latest editor draft was not saved or pen drew underneath: %v", items)
	}
	if !doc.Dirty || !a.lastAutosave.IsZero() {
		t.Fatal("Done did not make the updated notebook eligible for prompt autosave")
	}
	var archive bytes.Buffer
	if err := document.SaveDott(&archive, doc, nil); err != nil {
		t.Fatal(err)
	}
	notePath := filepath.Join(dir, "reopen.dott")
	if err := os.WriteFile(notePath, archive.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := document.OpenFile(notePath)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Pages[0].TopLayer().Items[0].(*document.RawElement).Text(); got != draft {
		t.Fatalf("draft after reopen = %q, want %q", got, draft)
	}
}
