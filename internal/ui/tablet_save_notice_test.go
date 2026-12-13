//go:build tabletpreview

package ui

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTabletNotebookSaveIsSilentButFailureShows(t *testing.T) {
	a := newSharedApp(t)
	a.doSave(false, true)
	for len(a.saving) > 0 {
		select {
		case done := <-a.results:
			if done != nil {
				done()
			}
		case <-time.After(10 * time.Second):
			t.Fatal("autosave did not finish")
		}
	}
	if _, err := os.Stat(a.path); err != nil || a.toast != "" {
		t.Fatalf("first autosave file=%v, toast=%q", err, a.toast)
	}
	a.savedUpTo(a.path, nil, "Saved", a.doc.Edits)
	if a.toast != "" {
		t.Fatalf("successful save showed %q", a.toast)
	}
	a.savedUpTo(a.path, errors.New("test write error"), "Saved", a.doc.Edits)
	if !strings.HasPrefix(a.toast, "Save failed") {
		t.Fatalf("missing save error: %q", a.toast)
	}
}
