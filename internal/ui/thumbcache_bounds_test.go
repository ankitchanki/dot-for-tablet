package ui

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"dot/internal/document"
)

func TestThumbnailRejectsOversizedRaster(t *testing.T) {
	for _, sz := range []struct {
		w, h int
		ok   bool
	}{
		{300, 420, true},
		{2049, 4, false},
		{1800, 1800, false},
	} {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, sz.w, sz.h))); err != nil {
			t.Fatal(err)
		}
		im, ok := decodeThumbPNG(b.Bytes())
		if ok != sz.ok || (im != nil) != sz.ok {
			t.Errorf("cover %dx%d: accepted=%v image=%v", sz.w, sz.h, ok, im != nil)
		}
	}
}

func TestNoteThumbFallsBackToNotebookWhenCoverIsTooLarge(t *testing.T) {
	path := filepath.Join(isolate(t), "oversized-cover.dott")
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewGray(image.Rect(0, 0, 2049, 4))); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := document.SaveDott(f, document.New(), cover.Bytes()); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	th, heavy := noteThumb(path)
	if !heavy || th.img == nil || th.pages != 1 {
		t.Fatalf("notebook fallback not used: heavy=%v image=%v pages=%d", heavy, th.img != nil, th.pages)
	}
	if th.img.Bounds().Dx() > 300 || th.img.Bounds().Dy() > 420 {
		t.Fatalf("fallback is not a grid thumbnail: %v", th.img.Bounds())
	}
}
