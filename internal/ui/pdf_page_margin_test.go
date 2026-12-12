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
	"dot/internal/marks"
	"dot/internal/pdf"
)

func TestTabletPDFPageMarginDragAndReopen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var data bytes.Buffer
	paper := document.New()
	paper.Pages = append(paper.Pages, paper.Pages[0].Clone())
	if err := export.PDF(&data, paper); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "source.pdf")
	if err := os.WriteFile(source, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := pdf.PageText(source, 0); err != nil {
		t.Fatal(err)
	}
	doc := document.NewPDFDocument(source, [][2]float32{{595, 842}, {595, 842}})
	a, notes := newKeyApp(t, doc).App, newKeyApp(t, document.New()).App
	path := filepath.Join(dir, "reading.dott")
	a.path, a.winTitle = path, "reading — dot!"
	notes.path, notes.pageNotesParent, notes.isPane = filepath.Join(dir, "page-notes.dott"), a, true
	a.pane, a.paneActive = notes, true
	a.pageNotes.page = 2
	a.cv.RestorePDFView(marks.PDFView{Zoom: 2.4, X: 16, Y: 1007})
	var router input.Router
	var ops op.Ops
	now := time.Now()
	viewport := image.Pt(1280, 900)
	frame := func() {
		now = now.Add(20 * time.Millisecond)
		ops.Reset()
		gtx := C{Ops: &ops, Source: router.Source(), Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(viewport)}
		a.layoutWindow(gtx)
		router.Frame(&ops)
	}
	send := func(kind pointer.Kind, src pointer.Source, pt f32.Point) {
		router.Queue(pointer.Event{Kind: kind, Source: src, Buttons: pointer.ButtonPrimary, PointerID: 8, Position: pt})
		frame()
	}
	frame()
	v, ready, _ := a.cv.PDFView()
	if !ready || v.Zoom != 2.4 || v.Page != 2 {
		t.Fatalf("PDF fixture view %+v", v)
	}
	// The margin toggle is the third icon from the header's right edge.
	toggle := f32.Pt(float32(viewport.X-98), 24)
	send(pointer.Press, pointer.Touch, toggle)
	send(pointer.Release, pointer.Touch, toggle)
	frame()
	if !a.pageNotes.margin.Enabled || a.pane != notes || a.pageNotes.page != 2 {
		t.Fatal("opening the margin replaced the paired page note")
	}
	gtx := C{Constraints: layout.Exact(viewport), Metric: unit.Metric{PxPerDp: 1}}
	start, gutter := pageMarginGeometry(gtx, a.pageNotes.margin)
	if start < viewport.X/2 || gutter <= 0 {
		t.Fatal("margin didn't give more space to the reader")
	}
	at := f32.Pt(float32(start+gutter/2), 400)
	send(pointer.Press, pointer.Touch, at)
	send(pointer.Move, pointer.Touch, at.Add(f32.Pt(-125, 0)))
	send(pointer.Release, pointer.Touch, at.Add(f32.Pt(-125, 0)))
	width := a.pageNotes.margin.Width
	if width < 36 || width > 47 || marks.Of(path).Margin.Width != width {
		t.Fatalf("routed divider did not save a larger margin: %d", width)
	}
	got, _, _ := a.cv.PDFView()
	if v != got {
		t.Fatalf("divider altered manual PDF view from %+v to %+v", v, got)
	}
	// Write through the actual routed right-canvas text editor.
	notes.cv.SetTool(canvas.Text)
	left, gutter := pageMarginGeometry(gtx, a.pageNotes.margin)
	textAt := f32.Pt(float32(left+gutter+170), 300)
	send(pointer.Press, pointer.Mouse, textAt)
	send(pointer.Release, pointer.Mouse, textAt)
	if !notes.cv.Editing() {
		t.Fatal("resized margin is not writable")
	}
	router.Queue(key.EditEvent{Text: "Margin note stays with page two"})
	frame()
	if !a.closePageNotes() {
		t.Fatal("margin draft didn't save")
	}
	writing, err := document.OpenFile(notes.path)
	if err != nil || len(writing.Pages[0].TopLayer().Items) != 1 || writing.Pages[0].TopLayer().Items[0].(*document.RawElement).Text() != "Margin note stays with page two" {
		t.Fatalf("couldn't reopen margin text: %v", err)
	}
	if original, err := os.ReadFile(source); err != nil || !bytes.Equal(original, data.Bytes()) || doc.Dirty {
		t.Fatal("writable margin modified the source PDF or reader document")
	}
	// Restore from disk into a fresh session, then narrow and grow again.
	if err := marks.Load(); err != nil {
		t.Fatal(err)
	}
	a.pageNotes = pdfPageNotesState{page: 2}
	a.pane, a.paneActive = notes, true
	frame()
	if m := a.pageNotes.margin; !m.Enabled || m.Width != width {
		t.Fatalf("reopened PDF lost margin preference: %+v", m)
	}
	viewport = image.Pt(500, 800)
	frame()
	if !a.paneActive || a.pane != notes {
		t.Fatal("narrow PDF view should retain the original note tab")
	}
	viewport = image.Pt(1280, 900)
	frame()
	if a.pageNotes.margin.Width != width || a.pane != notes {
		t.Fatal("growing the window reset the margin or changed pages")
	}
}
