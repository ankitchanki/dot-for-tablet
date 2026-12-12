package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/x/explorer"

	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/pdf"
)

func receiveExport(t *testing.T, a *App) {
	t.Helper()
	select {
	case f := <-a.results:
		f()
	case <-time.After(20 * time.Second):
		t.Fatal("export worker did not finish")
	}
}

func TestExportGenerationAndRequest(t *testing.T) {
	a := exportTestApp(2)
	s := &a.exportUI
	pages, _ := a.exportPages()
	a.updateExport(pages)
	old := s.key
	s.quality = export.Small
	a.saveExport()
	request := s.pending
	a.saveExport()
	if request == nil || s.pending != request || request.key == old || !s.busy {
		t.Fatal("latest choices were not queued exactly once")
	}
	receiveExport(t, a)
	if s.pending != request || s.data != nil || s.busy {
		t.Fatal("old result overwrote or dropped the pending newer choices")
	}
	a.updateExport(pages)
	a.cancelExport()
	a.exportPDF()
	receiveExport(t, a)
	if !s.on || s.pending != nil || s.data != nil || s.err != nil || s.busy {
		t.Fatal("closed generation leaked into reopened dialog")
	}
	a.updateExport(pages)
	receiveExport(t, a)
	if len(s.data) == 0 || s.err != nil {
		t.Fatalf("reopened dialog did not get a fresh PDF: %v", s.err)
	}
	replacement := a.doc.Snapshot()
	a.doc = replacement
	if a.exportKey(pages) == s.key {
		t.Fatal("same edit count in another notebook must not reuse PDF bytes")
	}
}

type artificialExportWriter struct {
	n             int
	err, closeErr error
	closed        bool
	writes        int
}

func (w *artificialExportWriter) Write([]byte) (int, error) { w.writes++; return w.n, w.err }
func (w *artificialExportWriter) Close() error              { w.closed = true; return w.closeErr }

func TestExportFileShortWriteCloseAndPickerCancel(t *testing.T) {
	commitErr := errors.New("provider rejected close")
	w := &artificialExportWriter{n: 1, closeErr: commitErr}
	err := saveExportFile(func(string) (io.WriteCloser, error) { return w, nil }, "out.pdf", []byte("data"))
	if !w.closed || !errors.Is(err, io.ErrShortWrite) || !errors.Is(err, commitErr) {
		t.Fatalf("lost short write or close failure: %v", err)
	}
	err = saveExportFile(func(string) (io.WriteCloser, error) { return nil, explorer.ErrUserDecline }, "out.pdf", nil)
	if !errors.Is(err, explorer.ErrUserDecline) {
		t.Fatalf("picker cancellation became a write: %v", err)
	}
}

func TestExportCancellationNeverWritesStaleBytes(t *testing.T) {
	for _, before := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		w := &artificialExportWriter{n: 4}
		opened := false
		if before {
			cancel()
		}
		err := saveCurrentExportFile(ctx, func(string) (io.WriteCloser, error) {
			opened = true
			cancel() // Simulate a document switch while the native picker is open.
			return w, nil
		}, "out.pdf", []byte("data"))
		cancel()
		if !errors.Is(err, context.Canceled) || w.writes != 0 || opened == before || w.closed != opened {
			t.Fatalf("before picker=%t: opened=%t closed=%t writes=%d err=%v", before, opened, w.closed, w.writes, err)
		}
	}
}

func TestExportCurrentPDFPreservesOriginalAndAnnotations(t *testing.T) {
	plain := exportTestApp(2).doc
	for i, tag := range []string{"FIRST ORIGINAL", "SECOND ORIGINAL"} {
		plain.Pages[i].TopLayer().Items = []document.Item{document.NewText(f32.Pt(30, 30), 14, document.Black, tag)}
	}
	raw, err := renderExportPDF(plain, export.Original)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "source.pdf")
	if err := os.WriteFile(src, raw, 0600); err != nil {
		t.Fatal(err)
	}
	sizes, err := pdf.PageSizes(src)
	if err != nil || len(sizes) != 2 {
		t.Fatalf("source not reopened: %v %v", sizes, err)
	}
	a := exportTestApp(2)
	a.setDocument(document.NewPDFDocument(src, sizes), "")
	a.exportPDF()
	now := time.Now()
	frame := func() {
		now = now.Add(17 * time.Millisecond)
		var ops op.Ops
		a.cv.Layout(layout.Context{Ops: &ops, Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(900, 520))})
	}
	frame()
	a.cv.ScrollToPage(1)
	for range 90 {
		frame()
	}
	a.exportUI.mode = exportCurrent
	p := a.doc.Pages[1]
	p.TopLayer().Items = append(p.TopLayer().Items,
		document.NewText(f32.Pt(45, 95), 14, document.Black, "ANNOTATION ON TWO"),
		&document.Stroke{Tool: document.ToolPen, Width: 6, Color: color.NRGBA{R: 231, A: 255},
			Points: []f32.Point{{X: 45, Y: 145}, {X: 100, Y: 145}}})
	pages, _ := a.exportPages()
	if len(pages) != 1 || pages[0] != 1 {
		t.Fatalf("requested current page 2, got %v", pages)
	}
	a.updateExport(pages)
	receiveExport(t, a)
	if a.exportUI.err != nil {
		t.Fatal(a.exportUI.err)
	}
	name := filepath.Join(t.TempDir(), "export.pdf")
	if err := saveExportFile(func(path string) (io.WriteCloser, error) { return os.Create(path) }, name, a.exportUI.data); err != nil {
		t.Fatal(err)
	}
	if sizes, err := pdf.PageSizes(name); err != nil || len(sizes) != 1 {
		t.Fatalf("output must reopen as one real PDF page: %v %v", sizes, err)
	}
	text, err := pdf.PageText(name, 0)
	if err != nil || !strings.Contains(string(text), "SECOND ORIGINAL") ||
		!strings.Contains(string(text), "ANNOTATION ON TWO") || strings.Contains(string(text), "FIRST ORIGINAL") {
		t.Fatalf("wrong source or missing annotation: %v %s", err, string(text))
	}
	im, err := pdf.Render(name, 0, 72)
	if err != nil {
		t.Fatal(err)
	}
	if pix := im.RGBAAt(70, 145); pix.R < 180 || pix.G > 45 || pix.B > 45 {
		t.Fatalf("native ink missing at known position: %v", pix)
	}
	unchanged, err := os.ReadFile(src)
	if err != nil || !bytes.Equal(raw, unchanged) {
		t.Fatalf("export modified source: %v", err)
	}
}

func TestExportMissingPDFSourceDoesNotReturnBlankFallback(t *testing.T) {
	d := document.NewPDFDocument("", [][2]float32{{200, 200}})
	if data, err := renderExportPDF(d, export.Original); err == nil || data != nil {
		t.Fatalf("missing original should fail, not make a blank page (%d bytes, %v)", len(data), err)
	}
}
