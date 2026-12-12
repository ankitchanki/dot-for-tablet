//go:build linux && tabletpreview

package ui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTabletOpenWithAtomicPublishNeverReplacesExistingFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, ".opening-fixture")
	dst := filepath.Join(dir, "A.pdf")
	if err := os.WriteFile(src, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishSharedPDF(src, dst); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected collision, got %v", err)
	}
	for path, want := range map[string]string{src: "new", dst: "existing"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("unexpected contents %q, %v", got, err)
		}
	}
	other := filepath.Join(dir, "A 2.pdf")
	if err := publishSharedPDF(src, other); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp still present: %v", err)
	}
	if got, err := os.ReadFile(other); err != nil || string(got) != "new" {
		t.Fatalf("unexpected contents %q, %v", got, err)
	}
}
