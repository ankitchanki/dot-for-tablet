//go:build tabletpreview

package ui

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/marks"
	"dot/internal/pdf"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestTabletStudyLinkPathSafety(t *testing.T) {
	root, out := t.TempDir(), filepath.Join(t.TempDir(), "secret.dott")
	if err := os.WriteFile(out, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(root, "outside.dott")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{out, "../secret.dott", "outside.dott", "file://outside.dott", "foo.txt"} {
		if _, err := studyResolve(root, path); err == nil {
			t.Errorf("resolved outside library or unsupported: %q", path)
		}
	}
	note := filepath.Join(root, "my note.dott")
	if err := os.WriteFile(note, []byte("exists"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := studyResolve(root, filepath.Base(note))
	if err != nil || got != note {
		t.Fatalf("didn't resolve an ordinary file: %q %v", got, err)
	}
}

func TestTabletStudyLinkPhraseSpans(t *testing.T) {
	raw := []rune("Parking only. National\r\n Park; पार्क. National park.")
	got := phraseSpans(raw, "national park", 100)
	if len(got) != 2 || string(raw[got[0][0]:got[0][0]+got[0][1]]) != "National\r\n Park" {
		t.Fatalf("wrong spans: %v", got)
	}
	if spans := phraseSpans(raw, "park", 100); len(spans) != 2 {
		t.Fatalf("partial word incorrectly matched: %v", spans)
	}
	if spans := phraseSpans(raw, "पार्क", 100); len(spans) != 1 {
		t.Fatalf("Hindi phrase not matched: %v", spans)
	}
}

func TestTabletStudyLinkEntryPeekOpenReturnAndExcerpt(t *testing.T) {
	// Other UI tests use and remove their own per-test Wazero directories,
	// sometimes while a background page worker is still draining. Use an
	// isolated renderer process for this link/peek/navigation integration.
	if os.Getenv("DOT_STUDY_LINK_TEST_CHILD") == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestTabletStudyLinkEntryPeekOpenReturnAndExcerpt$", "-test.v")
		cmd.Env = append(os.Environ(), "DOT_STUDY_LINK_TEST_CHILD=1", "EGL_PLATFORM=surfaceless")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolated PDF link round trip failed: %v\n%s", err, out)
		}
		return
	}
	defer pdf.Trim(nil, 0)
	config, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	source := document.New()
	source.Pages = append(source.Pages, source.Pages[0].Clone())
	for _, p := range source.Pages {
		p.TopLayer().Items = append(p.TopLayer().Items, document.NewText(f32.Pt(95, 245), 19, document.Black, "National park and wildlife"))
	}
	var pdfBytes bytes.Buffer
	if err := export.PDF(&pdfBytes, source); err != nil {
		t.Fatal(err)
	}
	pdfPath := filepath.Join(root, "reading.pdf")
	if err := os.WriteFile(pdfPath, pdfBytes.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	in := document.NewPDFDocument(pdfPath, [][2]float32{{595, 842}, {595, 842}})
	sourcePath, targetPath := filepath.Join(root, "reading.dott"), filepath.Join(root, "wildlife.dott")
	if err := reserveNotebookSave(sourcePath)(in); err != nil {
		t.Fatal(err)
	}
	target := document.New()
	target.Pages = append(target.Pages, target.Pages[0].Clone())
	document.LinkToPage(target.Pages[1])
	pageID := target.Pages[1].ID
	target.Pages[1].TopLayer().Items = append(target.Pages[1].TopLayer().Items,
		&document.Stroke{Tool: document.ToolPen, Width: 2, Color: document.Black, Points: []f32.Point{{X: 80, Y: 160}, {X: 140, Y: 165}}},
		document.NewText(f32.Pt(78, 200), 20, document.Black, "Saved wildlife notes"))
	if err := reserveNotebookSave(targetPath)(target); err != nil {
		t.Fatal(err)
	}

	a := newKeyApp(t, in).App
	a.cfg.SaveDir, a.cfg.HomeTourDone = root, true
	a.results = make(chan func(), 64)
	a.setDocument(in, sourcePath)
	a.cv.RestorePDFView(marks.PDFView{Zoom: 1.35, X: 7, Y: 35})
	var router input.Router
	var ops op.Ops
	var g C
	sz := image.Pt(1250, 900)
	now := time.Now()
	frame := func() {
		a.drainResults()
		if a.pane != nil {
			a.pane.drainResults()
		}
		now = now.Add(16 * time.Millisecond)
		ops.Reset()
		g = C{Now: now, Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(sz)}
		a.winTitle = a.baseName() + " — dot!"
		a.layoutWindow(g)
		router.Frame(&ops)
	}
	tap := func(at f32.Point) {
		for _, k := range []pointer.Kind{pointer.Press, pointer.Release} {
			router.Queue(pointer.Event{Kind: k, Source: pointer.Touch, Position: at, PointerID: 40, Time: time.Duration(now.UnixNano())})
			frame()
		}
		frame()
	}
	wait := func(f func() bool, msg string) {
		t.Helper()
		end := time.Now().Add(8 * time.Second)
		for !f() && time.Now().Before(end) {
			time.Sleep(5 * time.Millisecond)
			frame()
		}
		if !f() {
			t.Fatalf("%s; issue %q, toast %q, loading %q", msg, a.studyLinks.problem, a.toast, a.loading)
		}
	}
	frame()
	s := &a.studyLinks
	a.showMenu = true
	s.newLink.Click()
	frame()
	wait(func() bool { return s.composer && len(s.files) > 0 }, "composer didn't load")
	s.phrase.SetText("national park")
	s.target, _ = studyRelative(root, targetPath)
	s.pageNum.SetText("2")
	s.exact.Value = true
	s.save.Click()
	frame()
	wait(func() bool { return s.placement.owner != nil && s.placement.drawn.X > 0 }, fmt.Sprintf("exact destination picker did not render: mode=%v owner=%v size=%v drawn=%v", s.exact.Value, s.placement.owner != nil, s.placement.size, s.placement.drawn))
	tap(f32.Pt(float32(sz.X/2), float32(sz.Y/2)))
	if !s.placement.exact {
		t.Fatal("destination thumbnail did not capture an exact target spot")
	}
	s.placement.confirm.Click()
	frame()
	wait(func() bool { return !s.composer && len(in.Pages[0].TopLayer().Items) == 1 }, "link not created")
	frame()
	var actual canvas.StudyMark
	a.cv.VisitStudyMarks(func(m canvas.StudyMark) { actual = m })
	if _, spot := actual.Target.Anchor.Region(); actual.Target.Anchor.PageID != pageID || actual.Width <= 0 || !spot {
		t.Fatalf("no linked exact keyword on original PDF: %+v", actual)
	}
	firstView, ok, _ := a.cv.PDFView()
	if !ok {
		t.Fatal("no current view")
	}
	tap(actual.Point.Add(f32.Pt(7, 7)))
	wait(func() bool { return s.preview.ready }, "actual touch did not produce Peek")
	if a.path != sourcePath || a.doc != in || s.preview.sample != "Saved wildlife notes" {
		t.Fatalf("preview replaced source or missed the destination: %q / %q", a.path, s.preview.sample)
	}
	s.open.Click()
	frame()
	wait(func() bool { return a.path == targetPath && len(s.history) == 1 }, "opening exact target failed")
	frame()
	if a.doc.Pages[a.cv.Current()].ID != pageID {
		t.Fatalf("wrong destination page %v", a.cv.Current())
	}
	if a.backDestination() != backStudy {
		t.Fatal("Back isn't bound to source")
	}
	backGesture{commit: true}.apply(a, backStudy)
	wait(func() bool { return a.path == sourcePath && len(s.history) == 0 }, "return to source failed")
	frame()
	v, ok, _ := a.cv.PDFView()
	if !ok || !studyNear(v.Zoom, firstView.Zoom) || !studyNear(v.X, firstView.X) || !studyNear(v.Y, firstView.Y) {
		t.Fatalf("did not restore exact source view: got %+v want %+v", v, firstView)
	}
	if len(a.doc.Pages[0].TopLayer().Items) != 1 {
		t.Fatal("link wasn't saved before navigation")
	}

	a.showMenu = true
	s.newExcerpt.Click()
	frame()
	if !s.composer || !s.excerpt {
		t.Fatal("excerpt composer unavailable")
	}
	s.phrase.SetText("National park and wildlife")
	s.save.Click()
	frame()
	wait(func() bool { return a.pageNotesActive() && len(a.pane.doc.Pages[0].TopLayer().Items) == 1 }, "excerpt not sent")
	q := a.pane
	item := q.doc.Pages[0].TopLayer().Items[0].(*document.RawElement)
	link, yes := document.StudyLinkOf(item)
	if _, ok := link.Anchor.Region(); !yes || !ok || link.Path != "reading.dott" || item.Text() != "National park and wildlife" {
		t.Fatalf("excerpt missing genuine source pointer or exact text: %+v, %q", link, item.Text())
	}
	frame()
	var sourceMark canvas.StudyMark
	q.cv.VisitStudyMarks(func(m canvas.StudyMark) { sourceMark = m })
	offset := f32.Pt(float32(sz.X/2), 48)
	tap(sourceMark.Point.Add(offset).Add(f32.Pt(2, 10)))
	if a.paneActive || a.pageNotes.narrowWriting {
		t.Fatal("backlink did not focus the source pane")
	}
	if !a.flushPageNotes() {
		t.Fatal("notes didn't save")
	}
	onDisk, err := document.OpenFile(q.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := document.StudyLinkOf(onDisk.Pages[0].TopLayer().Items[0].(*document.RawElement)); !ok {
		t.Fatal("backlink not persisted")
	}
	p, err := os.ReadFile(pdfPath)
	if err != nil || !bytes.Equal(p, pdfBytes.Bytes()) {
		t.Fatal("changed original PDF")
	}
}

func studyNear(a, b float32) bool { return math.Abs(float64(a-b)) < .04 }

func TestTabletStudyInkFallback(t *testing.T) {
	p := document.New().Pages[0]
	p.TopLayer().Items = append(p.TopLayer().Items,
		&document.Stroke{Tool: document.ToolPen, Width: 6, Color: document.Black, Points: []f32.Point{{X: 95, Y: 132}, {X: 200, Y: 132}}})
	img := studyInkPreview(p)
	if img == nil || img.Bounds().Dx() > 304 || img.Bounds().Dy() > 360 {
		t.Fatal("bounded ink preview not generated")
	}
	x, y := int(140*float32(img.Bounds().Dx())/p.Width), int(132*float32(img.Bounds().Dy())/p.Height)
	r, _, _, a := img.At(x, y).RGBA()
	if r > 16000 || a != 65535 {
		t.Fatalf("actual notebook ink missing, red=%d alpha=%d", r, a)
	}
}

func TestTabletStudySourceFollowsRenamesWithoutGuessing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := marks.Load(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	old, current := filepath.Join(root, "original.dott"), filepath.Join(root, "renamed again.dott")
	d := document.New()
	d.Pages = append(d.Pages, document.New().Pages[0])
	document.LinkToPage(d.Pages[1])
	id := d.Pages[1].ID
	d.Pages[0], d.Pages[1] = d.Pages[1], d.Pages[0] // same page, new position
	if err := reserveNotebookSave(old)(d); err != nil {
		t.Fatal(err)
	}
	a := newKeyApp(t, d).App
	a.cfg.SaveDir = root
	n := &noteInfo{name: "original", path: old}
	a.homeUI.cache = map[string]*noteInfo{old: n}
	a.renameNote(n, "renamed")
	a.renameNote(n, "renamed again")
	if n.path != current {
		t.Fatalf("rename actions failed: %q %q", n.path, a.toast)
	}
	if err := marks.Load(); err != nil {
		t.Fatal(err)
	}
	target := document.StudyLink{Path: filepath.Base(old), Anchor: document.StudyAnchor{Page: 1, PageID: id}}
	check := func() {
		t.Helper()
		o, err := openStudyDoc(root, target)
		if err != nil || o.path != current || o.page != 0 {
			t.Fatalf("did not locate actual anchored page after moves: %+v (%v)", o, err)
		}
	}
	check()
	// A different notebook now uses the old path. Never trust the name
	// alone or the old numeric index.
	if err := reserveNotebookSave(old)(document.New()); err != nil {
		t.Fatal(err)
	}
	check()
	// No page ID: retain old explicit path-only semantics, not an inferred
	// redirect. Then a duplicate with the same ID makes an anchored link
	// ambiguous, so fail instead of opening either version.
	legacy := target
	legacy.Anchor = document.StudyAnchor{Page: 0}
	o, err := openStudyDoc(root, legacy)
	if err != nil || o.path != old {
		t.Fatalf("legacy link was silently redirected: %+v %v", o, err)
	}
	if err := reserveNotebookSave(old)(d); err != nil {
		t.Fatal(err)
	}
	if _, err := openStudyDoc(root, target); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Fatalf("duplicated page ID needs an explicit choice, got %v", err)
	}
	// An in-library symlink replaced a known moved path; it must not expose
	// a document from outside the library, even when its page ID matches.
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "external.dott")
	if err := os.Rename(current, external); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, current); err != nil {
		t.Fatal(err)
	}
	if _, err := openStudyDoc(root, target); err == nil {
		t.Fatal("redirect followed a file outside the library")
	}
}

func TestTabletStudyRenameDoesNotOverwriteCaseDistinctNotebook(t *testing.T) {
	root := t.TempDir()
	path, existing := filepath.Join(root, "original.dott"), filepath.Join(root, "Original.dott")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(existing); err == nil {
		t.Skip("case-insensitive filesystem")
	}
	if err := os.WriteFile(existing, []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	a := newKeyApp(t, document.New()).App
	n := &noteInfo{name: "original", path: path}
	a.homeUI.cache = map[string]*noteInfo{path: n}
	a.renameNote(n, "Original")
	old, e1 := os.ReadFile(path)
	newer, e2 := os.ReadFile(existing)
	if e1 != nil || e2 != nil || string(old) != "first" || string(newer) != "second" || n.path != path || !strings.Contains(a.toast, "already exists") {
		t.Fatalf("rename must not overwrite a different file: %q %q %v %v %s", old, newer, e1, e2, a.toast)
	}
}
