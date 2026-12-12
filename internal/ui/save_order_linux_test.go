//go:build tabletpreview && linux

package ui

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"dot/internal/document"
)

// Delay one embedded asset without any assumptions about goroutine timing.
// The user removes that page and saves the new document before a slow
// background autosave has finished encoding its previous snapshot.
func TestTabletAutosaveCannotOverwriteNewerSave(t *testing.T) {
	t.Run("newer committed", func(t *testing.T) { checkDelayedAutosave(t, false) })
	t.Run("newer failed", func(t *testing.T) { checkDelayedAutosave(t, true) })
}
func checkDelayedAutosave(t *testing.T, failNewer bool) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	asset := filepath.Join(dir, "old.png")
	if err := syscall.Mkfifo(asset, 0600); err != nil {
		t.Fatal(err)
	}
	a := &App{doc: document.New(), path: filepath.Join(dir, "book.dott"), results: make(chan func(), 4)}
	page := document.New().Pages[0]
	page.Background = document.Background{Type: "pixmap", ImagePath: asset}
	a.doc.Pages = append(a.doc.Pages, page)
	a.doc.Dirty = true
	a.doSave(false, true)
	ready := make(chan *os.File, 1)
	go func() { w, _ := os.OpenFile(asset, os.O_WRONLY, 0600); ready <- w }()
	var w *os.File
	select {
	case w = <-ready:
		if w == nil {
			t.Fatal("failed to attach old asset writer")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("autosave did not start")
	}
	a.doc.Pages = a.doc.Pages[:1]
	a.doc.Edits++
	defer w.Close()
	// A directory at the destination forces rename to fail independently
	// of sandbox file permissions. Earlier work should then survive.
	if failNewer {
		if err := os.Mkdir(a.path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	a.saveNow(a.path)
	if a.doc.Dirty != failNewer {
		t.Fatalf("dirty=%v after newer save, want %v", a.doc.Dirty, failNewer)
	}
	if failNewer {
		if err := os.Remove(a.path); err != nil {
			t.Fatal(err)
		}
	}
	w.Write([]byte("old"))
	w.Close()
	select {
	case done := <-a.results:
		done()
	case <-time.After(10 * time.Second):
		t.Fatal("autosave did not finish")
	}
	got, err := document.OpenFile(a.path)
	if err != nil {
		t.Fatal(err)
	}
	want := 1
	if failNewer {
		want = 2
	}
	if len(got.Pages) != want || a.doc.Dirty != failNewer {
		t.Fatalf("pages on disk = %d want %d, dirty = %v want %v", len(got.Pages), want, a.doc.Dirty, failNewer)
	}
	notebookWrites.Lock()
	defer notebookWrites.Unlock()
	if notebookWrites.byPath[a.path] != nil {
		t.Fatal("retained write slot")
	}
}

func TestTabletQueuedSaveCompletionAfterSynchronousSave(t *testing.T) {
	a := &App{doc: document.New(), path: filepath.Join(t.TempDir(), "note.xopp"), results: make(chan func(), 1)}
	a.doc.Dirty = true
	a.doSave(false, true)
	select {
	case done := <-a.results:
		a.doc.Edits++
		a.doc.Pages[0].Width = 450
		a.saveNow(a.path)
		done()
	case <-time.After(5 * time.Second):
		t.Fatal("save stalled")
	}
	if a.doc.Dirty {
		t.Fatal("old completion re-marked newer edits dirty")
	}
}
