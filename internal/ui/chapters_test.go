//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dot/internal/document"
	"gioui.org/io/input"
	"gioui.org/io/key"
)

func TestTabletMyChaptersCreateNavigateRenameRemoveAndReopen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, err := os.ReadFile(filepath.Join("..", "pdf", "testdata", "outline.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	original := filepath.Join(dir, "original.pdf")
	if err = os.WriteFile(original, src, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "my-book.dott")
	d := document.NewPDFDocument(original, [][2]float32{{550, 850}, {550, 850}, {550, 850}})
	a := newKeyApp(t, d).App
	a.path = path
	a.results = make(chan func(), 8)
	var r input.Router
	focusEditor := false
	frame, tap := penDockTestFramesWithRouter(&r, image.Pt(820, 780), func(g C) {
		a.cv.Layout(g)
		if focusEditor {
			g.Execute(key.FocusCmd{Tag: &a.chapters.title})
			focusEditor = false
		}
		a.pagesPanel(g)
	})
	tapLabel := func(label string) {
		t.Helper()
		p, _ := paneTabBounds(&r, label)
		if p.Empty() {
			t.Fatalf("control missing: %s (%v)", label, r.AppendSemantics(nil))
		}
		c := p.Min.Add(p.Size().Div(2))
		tap(c.X, c.Y)
		frame()
	}
	jump := func(page int) {
		a.cv.ScrollToPage(page)
		for range 100 {
			frame()
		}
		if a.cv.Current() != page {
			t.Fatalf("expected active page %d, got %d", page, a.cv.Current())
		}
	}
	saveDone := func() {
		t.Helper()
		select {
		case cb := <-a.results:
			cb()
		case <-time.After(10 * time.Second):
			t.Fatal("save did not complete")
		}
		if a.doc.Dirty {
			t.Fatal("bookmark change was not saved:", a.toast)
		}
		frame()
	}
	frame()
	jump(1)
	tapLabel("My chapters")
	tapLabel("Add chapter here")
	edit := func(title string) {
		focusEditor = true
		frame()
		if !r.Source().Focused(&a.chapters.title) {
			t.Fatal("bookmark editor was not focusable")
		}
		r.Queue(key.EditEvent{Range: key.Range{Start: 0, End: a.chapters.title.Len()}, Text: title})
		frame()
		if a.chapters.title.Text() != title {
			t.Fatalf("editor did not accept keyboard input: %q", a.chapters.title.Text())
		}
	}
	edit("Regulatory framework")
	tapLabel("Save")
	saveDone()
	jump(2)
	tapLabel("Edit Regulatory framework")
	tapLabel("Add subchapter here")
	edit("Accreditation")
	tapLabel("Save")
	saveDone()
	parent, child := d.Chapters[0], d.Chapters[1]
	if child.Parent != parent.ID || document.LinkedPage(d.Pages, child.Source) != 2 {
		t.Fatal("wrong chapter hierarchy or source")
	}
	tapLabel("Edit Accreditation")
	edit("Quality assurance")
	tapLabel("Save")
	saveDone()

	// Reorder then reopen. The chapter still follows the same page, not its
	// previous ordinal. Delete that page and confirm navigation cannot jump.
	a.hist.Do(d, &document.MovePage{From: 2, To: 0})
	a.saveNow(path)
	reopened, err := document.OpenFile(path)
	if err != nil || len(reopened.Chapters) != 2 {
		t.Fatalf("reopen failed: %v", err)
	}
	a.setDocument(reopened, path)
	frame()
	jump(2)
	tapLabel("My chapters")
	tapLabel("Go to Quality assurance")
	for range 100 {
		frame()
	}
	if a.cv.Current() != 0 {
		t.Fatal("subchapter lost its page after reorder")
	}
	reopened.Pages = reopened.Pages[1:]
	a.cv.SetDocument(reopened)
	frame()
	jump(1)
	tapLabel("Go to Quality assurance")
	if a.cv.Current() != 1 || a.toast != "That page is no longer in the notebook." {
		t.Fatalf("deleted destination navigated: %d / %s", a.cv.Current(), a.toast)
	}

	tapLabel("Edit Regulatory framework")
	tapLabel("Remove bookmark")
	saveDone()
	if len(reopened.Chapters) != 1 || reopened.Chapters[0].Parent != "" {
		t.Fatal("root removal discarded or stranded child")
	}
	stranded, err := document.OpenFile(path)
	if err != nil || len(stranded.Chapters) != 1 || document.LinkedPage(stranded.Pages, stranded.Chapters[0].Source) != -1 {
		t.Fatal("missing destination did not survive disk round-trip", err)
	}
	if !a.hist.Undo(reopened) || len(reopened.Chapters) != 2 || reopened.Chapters[1].Parent != parent.ID {
		t.Fatal("root removal must be undoable")
	}
	raw, err := os.ReadFile(original)
	if err != nil || !bytes.Equal(raw, src) {
		t.Fatal("authored chapters changed original PDF")
	}
}
