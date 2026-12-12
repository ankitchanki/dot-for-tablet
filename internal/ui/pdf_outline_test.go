//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/input"

	"dot/internal/document"
)

func TestTabletPDFOutlinePanel(t *testing.T) {
	path := filepath.Join("..", "pdf", "testdata", "outline.pdf")
	doc := document.NewPDFDocument(path, [][2]float32{{550, 850}, {550, 850}, {550, 850}})
	a := newKeyApp(t, doc).App
	a.results = make(chan func(), 2)
	var r input.Router
	frame, tap := penDockTestFramesWithRouter(&r, image.Pt(820, 560), func(gtx C) {
		a.cv.Layout(gtx)
		a.pagesPanel(gtx)
	})
	tapLabel := func(label string) {
		t.Helper()
		b, _ := paneTabBounds(&r, label)
		if b.Empty() {
			t.Fatalf("outline control %q not visible", label)
		}
		p := b.Min.Add(b.Size().Div(2))
		tap(p.X, p.Y)
	}

	if a.pdfOutline.ready || a.pdfOutline.loading {
		t.Fatal("PDF outline must not load without an explicit tap")
	}
	tapLabel("PDF outline")
	select {
	case done := <-a.results:
		done()
	case <-time.After(20 * time.Second):
		t.Fatal("PDF outline not loaded after tapping")
	}
	if !a.pdfOutline.active || len(a.pdfOutline.entries) != 3 {
		t.Fatalf("outline panel not active: %+v", a.pdfOutline.entries)
	}
	frame()
	// A tap on the first bookmark after reordering source page 0 jumps to
	// the second notebook page, not the source page number.
	a.doc.Pages[0], a.doc.Pages[1] = a.doc.Pages[1], a.doc.Pages[0]
	tapLabel(a.pdfOutline.entries[0].Title)
	for range 70 {
		frame()
	}
	if a.cv.Current() != 1 {
		t.Fatalf("jump did not use the reordered notebook page: %d", a.cv.Current())
	}
	tapLabel("Show pages")
	if a.pdfOutline.active {
		t.Fatal("Show pages did not restore the original thumbnail panel")
	}
}

func TestTabletPDFOutlineDiscardsStaleResult(t *testing.T) {
	path := filepath.Join("..", "pdf", "testdata", "outline.pdf")
	doc := document.NewPDFDocument(path, [][2]float32{{550, 850}})
	a := newKeyApp(t, doc).App
	a.results = make(chan func(), 2)
	a.syncOutlineSource(path)
	a.requestOutline(path)
	a.setDocument(document.New(), "")
	select {
	case done := <-a.results:
		done()
	case <-time.After(20 * time.Second):
		t.Fatal("async outline did not return")
	}
	if a.pdfOutline.ready || a.pdfOutline.active {
		t.Fatal("outline from old notebook leaked into current notebook")
	}
}

func TestTabletPDFOutlineWithoutBookmarksKeepsThumbnails(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "pdf", "testdata", "outline.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	pdfPath := filepath.Join(t.TempDir(), "plain.pdf")
	if err = os.WriteFile(pdfPath, bytes.Replace(src, []byte("/Outlines 6 0 R"), []byte("               "), 1), 0600); err != nil {
		t.Fatal(err)
	}
	doc := document.NewPDFDocument(pdfPath, [][2]float32{{550, 850}, {550, 850}, {550, 850}})
	a := newKeyApp(t, doc).App
	a.results = make(chan func(), 2)
	frame, tap := penDockTestFrames(image.Pt(820, 560), func(gtx C) {
		a.cv.Layout(gtx)
		a.pagesPanel(gtx)
	})
	tap(55, 53)
	select {
	case done := <-a.results:
		done()
	case <-time.After(20 * time.Second):
		t.Fatal("plain PDF outline did not return")
	}
	frame()
	if o := a.pdfOutline; !o.ready || o.failed || o.active || len(o.entries) != 0 || len(a.thumbClicks) != 3 {
		t.Fatal("plain PDF did not retain its thumbnail panel")
	}
}
