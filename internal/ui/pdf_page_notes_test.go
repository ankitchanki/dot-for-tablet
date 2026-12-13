//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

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
)

func TestTabletPDFPageNotesEntryReopenAndPages(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	src := document.New()
	src.Pages = append(src.Pages, src.Pages[0].Clone())
	for _, p := range src.Pages {
		l := p.TopLayer()
		l.Items = append(l.Items, document.NewText(f32.Pt(52, 67), 22, document.Black, "Public Administration"))
		for i, line := range []string{"A. Constitutional framework", "1. Understand each principle before memorising an example.", "2. Compare how the two institutions exercise oversight.", "3. Use the margin to save an exam-oriented example.", "B. Revision checklist", "Review definitions, one case, and a common mistake."} {
			l.Items = append(l.Items, document.NewText(f32.Pt(52, float32(120+i*38)), 13, document.Black, line))
		}
	}
	var b bytes.Buffer
	if err := export.PDF(&b, src); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "sample.pdf")
	if err := os.WriteFile(f, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	d := document.NewPDFDocument(f, [][2]float32{{595, 842}, {595, 842}})
	path := filepath.Join(t.TempDir(), "reading.dott")
	if err := reserveNotebookSave(path)(d); err != nil {
		t.Fatal(err)
	}
	a := newKeyApp(t, d).App
	a.cfg.SaveDir = filepath.Dir(path)
	a.cfg.HomeTourDone = true
	dir := a.cfg.SaveDir
	a.results = make(chan func(), 16)
	a.setDocument(d, path)
	a.cv.Zoom = .45
	var ops op.Ops
	var router input.Router
	viewport := image.Pt(1280, 1000)
	now := time.Now()
	frame := func() {
		a.drainResults()
		if a.pane != nil {
			a.pane.drainResults()
		}
		now = now.Add(16 * time.Millisecond)
		ops.Reset()
		g := layout.Context{Now: now, Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(viewport)}
		if a.home {
			a.winTitle = "Home — dot!"
		} else {
			a.winTitle = a.baseName() + " — dot!"
		}
		a.layoutWindow(g)
		router.Frame(&ops)
	}
	tap := func(at image.Point, source pointer.Source) {
		for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
			var buttons pointer.Buttons
			if source == pointer.Mouse && kind == pointer.Press {
				buttons = pointer.ButtonPrimary
			}
			router.Queue(pointer.Event{Kind: kind, Source: source, Position: f32.Pt(float32(at.X), float32(at.Y)), PointerID: 3, Time: time.Duration(now.UnixNano()), Buttons: buttons})
			frame()
		}
		frame()
	}
	place := func(idx int) image.Point {
		var r image.Rectangle
		a.cv.VisitVisiblePDFPageTops(func(p *document.Page, rect image.Rectangle) {
			if p.Background.PDFPage == idx {
				r = rect
			}
		})
		if r.Empty() {
			t.Fatalf("page %d not clickable home=%v loading=%q cv=%v pages=%+v zoom=%v", idx+1, a.home, a.loading, a.cv.Current(), a.doc.Pages[0].Background, a.cv.Zoom)
		}
		b := pageNoteRect(r, []image.Rectangle{a.lastDock, a.tourUI.actions, a.tourUI.zoom, a.tourUI.menu}, 40, 3)
		at := b.Min.Add(b.Size().Div(2))
		if a.pageNotesActive() {
			at.Y += 44
		}
		return at
	}
	wait := func(label string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(7 * time.Second)
		for !ok() && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
			frame()
		}
		if !ok() {
			t.Fatal(label)
		}
	}
	capture := func(name string) {
		proofs := os.Getenv("PAGE_NOTES_QA")
		if proofs == "" {
			return
		}
		t.Helper()
		for range 55 {
			frame()
			time.Sleep(8 * time.Millisecond)
		}
		w, err := headless.NewWindow(viewport.X, viewport.Y)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Release()
		if err = w.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		im := image.NewRGBA(image.Rectangle{Max: viewport})
		if err = w.Screenshot(im); err != nil {
			t.Fatal(err)
		}
		if err = os.MkdirAll(proofs, 0700); err != nil {
			t.Fatal(err)
		}
		z, err := os.Create(filepath.Join(proofs, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		if err = png.Encode(z, im); err != nil {
			t.Fatal(err)
		}
	}
	frame()
	notesDir := filepath.Join(config, "dot", "page-notes")
	if _, err := os.Stat(notesDir); !os.IsNotExist(err) {
		t.Fatal("page files were created before explicit tap", err)
	}
	tap(place(0), pointer.Touch)
	wait("page 1 did not open from the actual page icon", func() bool { return a.pageNotesActive() })
	frame()
	p1 := a.pane
	first := p1.path
	if a.pageNotes.page != 1 || p1.doc.Pages[0].Background.Style != document.StyleStudyMargins || len(p1.doc.Pages[0].Ruling().Margin) != 3 || len(p1.doc.Pages[0].TopLayer().Items) != 0 {
		t.Fatal("expected blank native notes for page 1")
	}
	// The PDF alone has the eye. Its former position on the writing
	// side must not leave a live, invisible toggle behind.
	checkEye := func(writing *App, x int) {
		t.Helper()
		if !writing.tourUI.menu.Empty() {
			t.Fatalf("duplicated corner chrome inside the notes pane: %v", writing.tourUI.menu)
		}
		tap(image.Pt(x+86, viewport.Y-32), pointer.Touch)
		if writing.cfg.KeepButtons || a.cfg.KeepButtons {
			t.Fatal("an invisible eye was active over paper")
		}
	}
	tapControl := func(label string) {
		t.Helper()
		b := settingsSemanticBounds(&router, label)
		if b.Empty() {
			t.Fatalf("missing control %q", label)
		}
		tap(b.Min.Add(b.Size().Div(2)), pointer.Touch)
	}
	checkPDF := func() {
		t.Helper()
		for _, label := range []string{"Show the page, zoom and undo buttons", "Hide the buttons"} {
			tapControl(label)
			if want := label == "Show the page, zoom and undo buttons"; a.cfg.KeepButtons != want || a.pane.cfg.KeepButtons {
				t.Fatalf("eye %q want %v actual left %v right %v", label, want, a.cfg.KeepButtons, a.pane.cfg.KeepButtons)
			}
		}
	}
	if p1.pageNoteFitWidth != viewport.X-viewport.X/2 {
		t.Fatal("a divider still occupies writing space")
	}
	checkTabs := func(wantNotes bool) {
		t.Helper()
		left, leftSelected := paneTabBounds(&router, "reading.pdf")
		right, rightSelected := paneTabBounds(&router, "Page 1 notes")
		if left.Empty() || right.Empty() || left.Min.Y != right.Min.Y || left.Max.X > right.Min.X || leftSelected == rightSelected || rightSelected != wantNotes {
			t.Fatalf("expected adjacent tabs in one row, note selected=%t: %v(%t) %v(%t)", wantNotes, left, leftSelected, right, rightSelected)
		}
	}
	tapTab := func(label string) {
		t.Helper()
		b, _ := paneTabBounds(&router, label)
		if b.Empty() {
			t.Fatalf("missing tab %q", label)
		}
		tap(b.Min.Add(b.Size().Div(2)), pointer.Touch)
	}
	checkTabs(true)
	tapTab("reading.pdf")
	checkTabs(false)
	if a.paneActive || a.keysOff || !p1.keysOff || p1.pageNoteFitWidth != viewport.X-viewport.X/2 {
		t.Fatal("wide tab selection hid/resized the notes pane or left the wrong focus active")
	}
	tapTab("Page 1 notes")
	checkTabs(true)
	capture("page-notes-blank")
	checkEye(p1, viewport.X/2)
	checkPDF()
	tapTab("Page 1 notes")
	for _, label := range []string{"Back to notebooks", "Pages", "More reader actions", "Show writable PDF margin"} {
		if r := settingsSemanticBounds(&router, label); r.Empty() || r.Max.Y > 44 || r.Dx() < 44 {
			t.Fatalf("shared compact row control %s: %v", label, r)
		}
	}
	// A hover into either side moves navigation/zoom without changing the
	// focused note or applying a magnification until the user taps.
	hover := func(x, y int) {
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: 9,
			Position: f32.Pt(float32(x), float32(y))})
		frame()
		frame()
	}
	z1, z2 := a.cv.Zoom, p1.cv.Zoom
	hover(300, 250)
	if !a.paneActive || a.studyReaderTarget() != a || a.tourUI.zoom.Empty() || !p1.tourUI.zoom.Empty() || a.cv.Zoom != z1 || p1.cv.Zoom != z2 {
		t.Fatalf("PDF hover did not transfer only the controls: target=%v zoom=%v / %v", a.studyReaderTarget() == a, a.tourUI.zoom, p1.tourUI.zoom)
	}
	tapControl("Pages")
	if !a.showPages || a.pagesPopup.panel.Empty() || a.pagesPopup.panel.Min.Y <= a.pageNotes.readerAnchor.Max.Y {
		t.Fatalf("header Pages was not anchored on the PDF: %v / %v", a.pagesPopup.panel, a.pageNotes.readerAnchor)
	}
	tapControl("Pages")
	hover(900, 250)
	if !a.paneActive || a.studyReaderTarget() != p1 || !a.tourUI.zoom.Empty() || p1.tourUI.zoom.Empty() || a.cv.Zoom != z1 || p1.cv.Zoom != z2 {
		t.Fatalf("notes hover active=%v target=%v rect=%v / %v zoom=%v / %v old=%v / %v pages=%v / %v hovered=%v/%v", a.paneActive, a.studyReaderTarget() == p1, a.tourUI.zoom, p1.tourUI.zoom, a.cv.Zoom, p1.cv.Zoom, z1, z2, a.showPages, p1.showPages, a.pageNotes.hovered, a.pageNotes.hoverRightSide)
	}
	tapControl("More reader actions")
	if !p1.showMenu {
		t.Fatal("writing menu missing")
	}
	pdfDoc, notesDoc := a.doc, p1.doc
	pdfZoom, notesZoom := a.cv.Zoom, p1.cv.Zoom
	tapControl("Settings")
	if !p1.settingsUI.over {
		t.Fatal("writing menu did not open Settings")
	}
	tap(image.Pt(viewport.X-20, 100), pointer.Touch)
	if p1.settingsUI.over {
		t.Fatal("Settings did not close")
	}
	if a.home || p1.home || a.pane != p1 || !a.paneActive || a.doc != pdfDoc || p1.doc != notesDoc ||
		a.cv.Zoom != pdfZoom || p1.cv.Zoom != notesZoom {
		t.Fatal("closing in-place settings changed the study panes or their zoom")
	}
	// Pointer on the right writes via the existing text tool. Use the same
	// mapped pointer source as the stylus tests and Gio's IME event route.
	p1.cv.SetTool(canvas.Text)
	tap(image.Pt(920, 250), pointer.Mouse)
	if !p1.cv.Editing() {
		t.Fatal("typing did not open in writing pane")
	}
	router.Queue(key.EditEvent{Text: "पेज 1: held draft"})
	frame()
	if got := p1.cv.Editor().Text(); got != "पेज 1: held draft" {
		t.Fatalf("wrong native editor text %q", got)
	}
	a.suspendPageNotes()
	if !p1.cv.Editing() {
		t.Fatal("checkpoint removed live text focus")
	}
	onDisk, err := document.OpenFile(first)
	if err != nil || onDisk.Pages[0].TopLayer().Items[0].(*document.RawElement).Text() != "पेज 1: held draft" {
		t.Fatal("focus-loss draft checkpoint did not survive reopen", err)
	}
	capture("page-notes-landscape")
	p1.applyFormat(func(f *document.PageFormat) {
		f.Background.Style = document.StyleDotted
		f.Background.Color = paperPresets[2].c
	})
	// Scroll alone must not select another note.
	a.cv.ScrollToPage(1)
	for range 100 {
		frame()
	}
	if a.pane != p1 || a.pageNotes.page != 1 {
		t.Fatal("scroll changed the bound notes pane")
	}
	tap(place(1), pointer.Touch)
	wait("did not select page 2", func() bool { return a.pageNotes.page == 2 && a.pane != p1 })
	frame()
	if a.pane.path == first || !document.IsDott(a.pane.path) || !isEmpty(a.pane.doc) {
		t.Fatal("page 2 did not get independently blank paper")
	}
	if len(a.pageNotes.fingerprints) != 1 {
		t.Fatal("fingerprint not retained across pages")
	}
	p2 := a.pane.path
	a.pane.cv.InsertText("Page 2 only")
	if !a.closePageNotes() {
		t.Fatal("could not close note pane")
	}
	sd, err := document.OpenFile(p2)
	if err != nil || sd.Pages[0].TopLayer().Items[0].(*document.RawElement).Text() != "Page 2 only" {
		t.Fatal("page 2 close did not save", err)
	}

	// Reopen the same source through Home's async recent-notebook entry.
	a.goHome()
	frame()
	a.openAsync(path, nil)
	wait("Recents notebook did not reopen", func() bool { return !a.home && a.loading == "" && a.doc != d })
	a.cv.Zoom = .45
	frame()
	a.cv.ScrollToPage(0)
	for range 100 {
		frame()
	}
	tap(place(0), pointer.Touch)
	wait("reopened file did not find page notes", func() bool { return a.pageNotesActive() })
	if a.pane.path != first || a.pageNotes.page != 1 ||
		a.pane.doc.Pages[0].Background.Style != document.StyleDotted ||
		a.pane.doc.Pages[0].Background.Color != paperPresets[2].c ||
		a.pane.doc.Pages[0].TopLayer().Items[0].(*document.RawElement).Text() != "पेज 1: held draft" {
		t.Fatal("failed page-1 binding or text/paper restore from Recents")
	}
	// Narrow fallback switches full-width views with header controls.
	viewport = image.Pt(480, 850)
	frame()
	if !a.pageNotes.narrowWriting || !a.paneActive {
		t.Fatal("narrow mode did not show notes")
	}
	capture("page-notes-narrow-writing")
	checkEye(a.pane, 0)
	tapTab("reading.pdf")
	if a.pageNotes.narrowWriting || a.paneActive {
		t.Fatal("narrow PDF toggle was not usable")
	}
	capture("page-notes-narrow-pdf")
	checkPDF()
	tapTab("Page 1 notes")
	if !a.pageNotes.narrowWriting || !a.paneActive {
		t.Fatal("narrow notes toggle failed")
	}
	tapControl("Note paper and ruling")
	if !a.pane.showSetup {
		t.Fatal("paper setup button didn't open native setup")
	}
	orig, err := os.ReadFile(f)
	if err != nil || !bytes.Equal(orig, b.Bytes()) || a.cfg.Dir() != dir {
		t.Fatal("source PDF changed", err)
	}
	total := 0
	filepath.WalkDir(notesDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && document.IsDott(p) {
			total++
		}
		return err
	})
	if total != 2 {
		t.Fatalf("want two exact-page notes, got %d", total)
	}
	for _, p := range a.cfg.Recent {
		if p == first || p == p2 {
			t.Fatal("private page sidecars appeared in Recents")
		}
	}
}

func TestTabletPDFPageNoteIconAvoidsChrome(t *testing.T) {
	page := image.Rect(20, 8, 400, 590)
	toolbar := image.Rect(330, 8, 412, 46)
	actions := image.Rect(355, 51, 405, 98)
	got := pageNoteRect(page, []image.Rectangle{toolbar, actions}, 40, 3)
	if got != image.Rect(357, 101, 397, 141) || got.Overlaps(toolbar) || got.Overlaps(actions) {
		t.Fatalf("bad page-note placement %v", got)
	}
	if got := pageNoteRect(image.Rect(20, 0, 57, 60), nil, 40, 3); !got.Empty() {
		t.Fatal("icon should not cross a clipped page")
	}
}

func TestTabletPDFPageNotesDoesNotAffectNormalSplit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, b := newKeyApp(t, document.New()).App, newKeyApp(t, document.New()).App
	a.winTitle = a.baseName() + " — dot!"
	a.pane, b.isPane, a.splitFrac = b, true, .5
	_, tap := penDockTestFrames(image.Pt(1280, 900), a.layoutWindow)
	tap(86, 868)
	tap(640+5+86, 868)
	if !a.cfg.KeepButtons || !b.cfg.KeepButtons {
		t.Fatal("ordinary Split View should retain both eyes")
	}
}
