//go:build tabletpreview

package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"dot/internal/document"
	"dot/internal/marks"
)

func TestTabletHomeToolbarAndResume(t *testing.T) {
	k := newPaletteApp(t)
	k.cfg.SaveDir = t.TempDir()
	k.cfg.HomeTourDone, k.cfg.SearchIntroDone = true, true
	k.home = true
	path := filepath.Join(k.cfg.Dir(), "Ecology.dott")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = document.SaveDott(f, document.New(), nil)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	n := &noteInfo{path: path, name: "Ecology", pages: 8}
	k.homeUI.all, k.homeUI.notes = []*noteInfo{n}, []*noteInfo{n}
	k.cfg.Recent = []string{filepath.Join(k.cfg.Dir(), "Removed.dott"), path}
	if err := marks.SetPDFView(path, marks.PDFView{Page: 4, Zoom: 1.0}); err != nil {
		t.Fatal(err)
	}
	if got := k.continueReadingPosition(n); got != "Page 4" {
		t.Fatalf("wrong position: %s", got)
	}

	var ops op.Ops
	frame := func() { k.fullFrame(&ops, image.Pt(1440, 900), 1.5) }
	tap := func(b image.Rectangle) {
		t.Helper()
		if b.Empty() {
			t.Fatal("target missing")
		}
		p := b.Min.Add(b.Size().Div(2))
		for i, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
			k.r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1, Time: time.Duration(i+1) * 16 * time.Millisecond, Position: f32.Pt(float32(p.X), float32(p.Y))})
			frame()
		}
	}
	frame()
	coords := k.homeUI.geo
	if !coords["settings-shortcut"].Overlaps(image.Rect(coords["settings-shortcut"].Min.X, coords["open"].Min.Y, coords["settings-shortcut"].Max.X, coords["open"].Max.Y)) {
		t.Fatal("Settings and Import are not in the same toolbar")
	}
	tap(coords["settings-shortcut"])
	if !k.settingsUI.on {
		t.Fatal("Settings shortcut did not open Settings")
	}
	k.leavePages()
	frame()
	deadline := time.Now().Add(2 * time.Second)
	b := settingsSemanticBounds(&k.r, "Continue reading: Ecology")
	for b.Empty() && time.Now().Before(deadline) {
		time.Sleep(16 * time.Millisecond)
		frame()
		b = settingsSemanticBounds(&k.r, "Continue reading: Ecology")
	}
	tap(b)
	for k.home && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		frame()
	}
	if k.home || k.path != path {
		t.Fatalf("resume did not reopen %s: path=%s, message=%s", path, k.path, k.toast)
	}
}
