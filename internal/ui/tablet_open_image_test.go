//go:build tabletpreview

package ui

import (
	"bytes"
	"dot/internal/document"
	"dot/internal/export"
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTabletOpenImageStartsSeparateNotebook(t *testing.T) {
	a := newSharedApp(t)
	a.home = false
	old := a.doc
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	q := documentQueue{files: make(chan sharedDocument, 1)}
	source := &incomingStream{Reader: bytes.NewReader(picture.Bytes())}
	q.offer(sharedDocument{stream: source, mime: "image/png", name: "Test.png"})
	drainIncoming(t, a, &q)
	if a.doc == old || a.home || !source.closed || !a.doc.Dirty ||
		len(old.Pages[0].TopLayer().Items) != 0 || len(a.doc.Pages[0].TopLayer().Items) != 1 {
		t.Fatal("Open with image didn't create a distinct notebook with the supplied image")
	}
}

func TestTabletOpenImageRejectsUnreadableImageAndPreservesNotebook(t *testing.T) {
	a := newSharedApp(t)
	a.home = false
	old := a.doc
	q := documentQueue{files: make(chan sharedDocument, 1)}
	source := &incomingStream{Reader: strings.NewReader("not a PNG")}
	q.offer(sharedDocument{stream: source, mime: "image/png", name: "Test.png"})
	drainIncoming(t, a, &q)
	if a.doc != old || !source.closed || !strings.Contains(a.toast, "Couldn't open:") {
		t.Fatal("invalid image should close its stream, preserve the existing notebook, and show an error")
	}
}

func TestTabletOpenMixedRepeatedHandoffs(t *testing.T) {
	a := newSharedApp(t)
	q := documentQueue{files: make(chan sharedDocument, 4)}
	var pic, pdf bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	if err := export.PDF(&pdf, document.New()); err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(1624))
	for i, n := range rng.Perm(24) {
		name, mime, data := "QA.png", "image/png", pic.Bytes()
		switch n % 4 {
		case 1:
			name, mime, data = "Repeat.pdf", "application/pdf", pdf.Bytes()
		case 2:
			name, mime, data = fmt.Sprintf("Note %d.md", i), "text/markdown", []byte("# QA note")
		case 3:
			name, mime, data = "QA.png", "image/png", []byte("unreadable image")
		}
		prev := a.doc
		source := &incomingStream{Reader: bytes.NewReader(data)}
		if !q.offer(sharedDocument{stream: source, mime: mime, name: name}) {
			t.Fatal("handoff lost")
		}
		for len(q.files) != 0 || a.loading != "" || len(a.saving) != 0 {
			q.poll(a)
			if len(q.files) == 0 && a.loading == "" && len(a.saving) == 0 {
				break
			}
			select {
			case done := <-a.results:
				if done != nil {
					done()
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("handoff %d pending: loading=%q saves=%d queued=%d", i, a.loading, len(a.saving), len(q.files))
			}
		}
		if a.loading != "" || !source.closed || len(q.files) != 0 {
			t.Fatalf("handoff %d did not settle", i)
		}
		switch n % 4 {
		case 0:
			if a.doc == prev || len(a.doc.Pages[0].TopLayer().Items) != 1 {
				t.Fatalf("image %d not opened separately", i)
			}
		case 1:
			if a.doc.Pages[0].Background.Type != "pdf" {
				t.Fatalf("PDF %d not rendered: %s", i, a.toast)
			}
		case 2:
			if strings.TrimSpace(textItems(t, a.doc)) != "QA note" {
				t.Fatalf("Markdown %d not opened", i)
			}
		case 3:
			if a.doc != prev || !strings.Contains(a.toast, "Couldn't open") {
				t.Fatalf("bad image %d replaced active notebook", i)
			}
		}
	}
	entries, err := os.ReadDir(filepath.Join(a.cfg.Dir(), ".pdfs"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "Repeat.pdf" {
		t.Fatalf("repeated PDF created extra copies: %v %v", entries, err)
	}
}
