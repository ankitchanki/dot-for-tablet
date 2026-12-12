//go:build !android && tabletpreview

package ui

import (
	"context"
	"dot/internal/document"
	"errors"
	"gioui.org/layout"
	"gioui.org/op"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
)

func TestStudyOCRGeometry(t *testing.T) {
	box := studyOCRBox(f32.Pt(60, 30), f32.Pt(10, 5))
	if box != [4]float32{10, 5, 60, 30} {
		t.Fatal(box)
	}
	if r := studyOCRCrop(image.Rect(8, 15, 108, 65), 100, 50, box); r != image.Rect(18, 20, 68, 45) {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := renderStudyOCR(ctx, "no file", 0, 200, 200, box); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestStudyOCRScanReal(t *testing.T) {
	path := os.Getenv("DOT_OCR_SCAN_FIXTURE")
	if path == "" {
		path = "testdata/ocr_bilingual_scan.pdf"
	}
	if !studyOCRAvailable() {
		t.Skip("use DOT_OCR_PREVIEW=1 with local Hindi/English models and scanned fixture")
	}
	img, err := renderStudyOCR(context.Background(), path, 0, 604.8, 432, [4]float32{12, 130, 595, 300})
	if err != nil {
		t.Fatal(err)
	}
	got, err := runStudyOCR(context.Background(), img, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "OFFLINE STUDY NOTES") || !strings.Contains(got, "मध्य प्रदेश") || strings.Contains(got, "OUTSIDE REGION") {
		t.Fatalf("OCR region returned %q", got)
	}
}

func TestStudyOCRScanToLinkedNotes(t *testing.T) {
	path := os.Getenv("DOT_OCR_SCAN_FIXTURE")
	if path == "" {
		path = "testdata/ocr_bilingual_scan.pdf"
	}
	if !studyOCRAvailable() {
		t.Skip("use DOT_OCR_PREVIEW=1 with local Hindi/English models and scanned fixture")
	}
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	doc := document.NewPDFDocument(path, [][2]float32{{604.8, 432}})
	a := newKeyApp(t, doc).App
	a.cfg.SaveDir, a.cfg.HomeTourDone = root, true
	a.results = make(chan func(), 64)
	a.setDocument(doc, filepath.Join(root, "scan.dott"))
	g := C{Ops: new(op.Ops), Constraints: layout.Exact(image.Pt(1250, 900))}
	s := &a.studyLinks.ocr
	wait := func(predicate func() bool) {
		t.Helper()
		window := time.Now().Add(15 * time.Second)
		for time.Now().Before(window) && !predicate() {
			time.Sleep(10 * time.Millisecond)
			a.drainResults()
		}
		if !predicate() {
			t.Fatalf("OCR/notes transition failed: stage %d, %q, %q", s.stage, s.problem, a.toast)
		}
	}
	box := [4]float32{12, 130, 595, 300}
	// Cancel an in-flight request and start afresh; the old generation must not insert text.
	a.startStudyOCR(g)
	a.readStudyOCR(g, box)
	s.close()
	if s.stage != 0 || a.pane != nil {
		t.Fatal("cancel had side effects")
	}
	a.startStudyOCR(g)
	a.readStudyOCR(g, box)
	wait(func() bool { return s.stage == 3 && s.editor.Text() != "" })
	if !strings.Contains(s.editor.Text(), "मध्य प्रदेश") {
		t.Fatal(s.editor.Text())
	}
	const corrected = "Reviewed scan: मध्य प्रदेश"
	s.editor.SetText(corrected)
	s.save.Click()
	a.studyOCRView(g)
	wait(func() bool { return a.pane != nil && a.pageNotesActive() })
	p := a.pane.doc.Pages[0]
	if len(p.TopLayer().Items) != 1 {
		t.Fatalf("not exactly one added note: %d", len(p.TopLayer().Items))
	}
	i := p.TopLayer().Items[0].(*document.RawElement)
	got, ok := document.StudyLinkOf(i)
	if !ok || got.Path != "scan.dott" || got.Anchor.Box != box || !strings.Contains(i.Inner, corrected) {
		t.Fatalf("not editable and source-linked: %+v, %+v", i, got)
	}
}
