//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/export"
)

func TestTabletDropInboxPreservesTheOtherTab(t *testing.T) {
	a, p := newSharedApp(t), newSharedApp(t)
	a.home, p.home = false, false
	a.pane, a.paneActive = p, true
	p.pageNotesParent = a // image insertion must work in a bound writing pane
	rootDoc, noteDoc := a.doc, p.doc
	q := documentQueue{files: make(chan sharedDocument, 1)}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 20, 15))); err != nil {
		t.Fatal(err)
	}
	source := &incomingStream{Reader: bytes.NewReader(picture.Bytes())}
	if !q.offer(sharedDocument{stream: source, name: "gallery.png", mime: "image/png", drop: true}) {
		t.Fatal("valid drop not queued")
	}
	drainIncoming(t, a, &q)
	if len(p.doc.Pages[0].TopLayer().Items) != 1 || len(a.doc.Pages[0].TopLayer().Items) != 0 ||
		a.pane != p || a.doc != rootDoc || p.doc != noteDoc || !source.closed || !p.doc.Dirty {
		t.Fatal("image was not isolated to the selected study tab")
	}
	imageItem := p.doc.Pages[0].TopLayer().Items[0].(*document.RawElement)
	if imageItem.Name != "image" {
		t.Fatalf("not an editable image: %q", imageItem.Name)
	}

	var pdf bytes.Buffer
	if err := export.PDF(&pdf, document.New()); err != nil {
		t.Fatal(err)
	}
	blocked := &incomingStream{Reader: bytes.NewReader(pdf.Bytes())}
	q.offer(sharedDocument{stream: blocked, name: "reading.pdf", mime: "application/pdf", drop: true})
	drainIncoming(t, a, &q)
	if a.pane != p || a.doc != rootDoc || p.doc != noteDoc || !blocked.closed || !strings.Contains(a.toast, "Close page notes") {
		t.Fatal("PDF drop broke the bound study pair or did not report the guard")
	}
	p.pageNotesParent = nil
	q.offer(sharedDocument{stream: &incomingStream{Reader: bytes.NewReader(pdf.Bytes())}, name: "reading.pdf", mime: "application/pdf", drop: true})
	drainIncoming(t, a, &q)
	for p.loading != "" || len(p.saving) != 0 {
		select {
		case done := <-p.results:
			done()
		case <-time.After(10 * time.Second):
			t.Fatalf("PDF drop timed out: %s", p.loading)
		}
	}
	if a.pane != p || a.doc != rootDoc || p.doc == noteDoc || p.doc.Pages[0].Background.Type != "pdf" {
		t.Fatalf("PDF wasn't opened in just the selected right tab: %s", p.toast)
	}
}

func TestTabletDropInboxRejectsUnsupportedAndMismatchedData(t *testing.T) {
	a := newSharedApp(t)
	doc := a.doc
	for _, mime := range []string{"text/plain", "image/jpeg", "application/pdf"} {
		q := documentQueue{files: make(chan sharedDocument, 1)}
		source := &incomingStream{Reader: strings.NewReader("plain text")}
		q.offer(sharedDocument{stream: source, name: "", mime: mime, drop: true})
		drainIncoming(t, a, &q)
		if a.doc != doc || !a.home || !source.closed || !strings.Contains(a.toast, "Couldn't import drop") {
			t.Fatalf("unsafe %q drop was routed as a normal import", mime)
		}
	}
}

func TestTabletDropImageFromHomeStartsNewNotebook(t *testing.T) {
	a := newSharedApp(t)
	old := a.doc
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 12, 8))); err != nil {
		t.Fatal(err)
	}
	q := documentQueue{files: make(chan sharedDocument, 1)}
	q.offer(sharedDocument{stream: &incomingStream{Reader: bytes.NewReader(picture.Bytes())}, mime: "image/png", drop: true})
	drainIncoming(t, a, &q)
	if a.home || a.doc == old || !a.doc.Dirty || len(a.doc.Pages[0].TopLayer().Items) != 1 {
		t.Fatal("image drop from the library did not create a new editable notebook")
	}
}
