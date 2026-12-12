//go:build tabletpreview && linux

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"dot/internal/document"
)

func homeSaveApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	a := &App{doc: document.New(), path: filepath.Join(t.TempDir(), "book.dott"), results: make(chan func(), 8)}
	a.cfg.SaveDir = t.TempDir()
	a.doc.Pages = append(a.doc.Pages, document.New().Pages[0])
	a.doc.Dirty = true
	return a
}

func homeSaveResult(t *testing.T, a *App) func() {
	t.Helper()
	select {
	case f := <-a.results:
		return f
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for Home")
		return nil
	}
}

// Delay an embedded image indefinitely. The Home button must return to
// the frame loop without letting a card reopen a stale document.
func TestTabletHomeSaveOffFrame(t *testing.T) {
	a := homeSaveApp(t)
	asset := filepath.Join(t.TempDir(), "image.png")
	if err := syscall.Mkfifo(asset, 0600); err != nil {
		t.Fatal(err)
	}
	a.doc.Pages[1].Background = document.Background{Type: "pixmap", ImagePath: asset}
	returned := make(chan struct{})
	ready := make(chan *os.File, 1)
	go func() { w, _ := os.OpenFile(asset, os.O_WRONLY, 0600); ready <- w }()
	ran := 0
	go func() { a.goHomeThen(func(*App) { ran++ }); close(returned) }()
	var w *os.File
	select {
	case w = <-ready:
		if w == nil {
			t.Fatal("no asset writer")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("save did not start")
	}
	defer w.Close()
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("Home waited for the image to load")
	}
	a.goHomeThen(func(*App) { t.Fatal("duplicate Home request") })
	if a.home || !a.homeUI.saving || !a.doc.Dirty || !a.menuBusy() || ran != 0 || a.homeUI.gen.Load() != 0 {
		t.Fatal("Home exposed before save")
	}
	if _, err := w.Write([]byte("test image")); err != nil {
		t.Fatal(err)
	}
	w.Close()
	homeSaveResult(t, a)()
	a.pageChanges()
	if !a.home || a.homeUI.saving || a.doc.Dirty || ran != 1 || a.homeUI.gen.Load() != 1 {
		t.Fatal("Home transition did not commit exactly once")
	}
	got, err := document.OpenFile(a.path)
	if err != nil || len(got.Pages) != 2 {
		t.Fatalf("saved notebook not immediately readable: %v", err)
	}
	homeSaveResult(t, a)() // finish the scan before cleanup
}

func TestTabletHomeSaveGuards(t *testing.T) {
	t.Run("write error", func(t *testing.T) {
		a := homeSaveApp(t)
		if err := os.Mkdir(a.path, 0700); err != nil {
			t.Fatal(err)
		}
		a.goHomeThen(func(*App) { t.Fatal("navigated after save failure") })
		homeSaveResult(t, a)()
		if a.home || a.homeUI.saving || !a.doc.Dirty || !strings.HasPrefix(a.toast, "Save failed:") {
			t.Fatalf("lost save failure or dirty flag: %q", a.toast)
		}
		if err := os.Remove(a.path); err != nil {
			t.Fatal(err)
		}
		a.goHome()
		homeSaveResult(t, a)()
		if !a.home || a.doc.Dirty {
			t.Fatal("failed to retry")
		}
		homeSaveResult(t, a)()
	})
	t.Run("intervening edit", func(t *testing.T) {
		a := homeSaveApp(t)
		a.goHome()
		done := homeSaveResult(t, a)
		a.doc.Edits++
		a.doc.Pages[0].Width = 450
		done()
		if a.home || a.homeUI.saving || !a.doc.Dirty {
			t.Fatal("new edit hidden by old save")
		}
	})
	t.Run("newer close save", func(t *testing.T) {
		a := homeSaveApp(t)
		a.goHome()
		done := homeSaveResult(t, a)
		a.doc.Edits++
		a.doc.Pages[0].Width = 450
		a.saveNow(a.path)
		done()
		if a.home || a.homeUI.saving || a.doc.Dirty {
			t.Fatal("queued Home completion overrode a newer close save")
		}
	})
	t.Run("replacement", func(t *testing.T) {
		a := homeSaveApp(t)
		a.goHome()
		done := homeSaveResult(t, a)
		a.doc = document.New()
		a.doc.Dirty = true
		done()
		if a.home || a.homeUI.saving || !a.doc.Dirty {
			t.Fatal("old save completion changed replacement")
		}
	})
	t.Run("clean", func(t *testing.T) {
		a := homeSaveApp(t)
		a.doc.Dirty = false
		a.goHome()
		if !a.home || a.homeUI.saving {
			t.Fatal("clean notebook entered the save path")
		}
		homeSaveResult(t, a)()
	})
}
