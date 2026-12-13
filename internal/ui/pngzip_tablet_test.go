//go:build tabletpreview

package ui

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/x/explorer"
)

func TestTabletStagePNGZipBeforePicker(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	buildErr := errors.New("page render failed")
	var builds, picks int
	failedPicker := func(string) (io.WriteCloser, error) {
		picks++
		return nil, explorer.ErrUserDecline
	}
	_, err := stagePNGZip("Notes", failedPicker, func(w io.Writer) (int, error) {
		w.Write([]byte("partial"))
		return 0, buildErr
	})
	if !errors.Is(err, buildErr) || picks != 0 {
		t.Fatalf("render failed = %v, picker opened %d times", err, picks)
	}
	build := func(w io.Writer) (int, error) {
		builds++
		_, err := io.WriteString(w, "finished archive")
		return 2, err
	}
	_, err = stagePNGZip("Notes", failedPicker, build)
	if !errors.Is(err, explorer.ErrUserDecline) || picks != 1 || builds != 1 {
		t.Fatalf("cancelled = %v, builds %d, picks %d", err, builds, picks)
	}

	var data bytes.Buffer
	count, err := stagePNGZip("Notes", func(name string) (io.WriteCloser, error) {
		if name != "Notes PNG.zip" || builds != 2 {
			t.Fatalf("bad name or picker opened too early: %s", name)
		}
		return &pngZipTestOutput{Buffer: &data}, nil
	}, build)
	if err != nil || count != 2 || data.String() != "finished archive" {
		t.Fatalf("saved = %d %q %v", count, data.String(), err)
	}
	staged, err := filepath.Glob(filepath.Join(os.TempDir(), "dot-png-export-*"))
	if err != nil || len(staged) != 0 {
		t.Fatalf("temporary files left behind: %v (%v)", staged, err)
	}
}

type pngZipTestOutput struct{ *bytes.Buffer }

func (*pngZipTestOutput) Close() error { return nil }
