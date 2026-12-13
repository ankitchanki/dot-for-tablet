package document

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestDottPreviewSkipsOversizedOptionalMembers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.dott")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(out)
	big, err := z.Create("preview.png")
	if err != nil {
		t.Fatal(err)
	}
	for left, zero := maxDottPreviewBytes+1, make([]byte, 64<<10); left > 0; {
		n, err := big.Write(zero[:min(left, len(zero))])
		if err != nil {
			t.Fatal(err)
		}
		left -= n
	}
	meta, err := z.Create("meta.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := meta.Write([]byte(`{"pages":3}`)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	b, pages, err := DottPreview(path)
	if err != nil || len(b) != 0 || pages != 3 {
		t.Fatalf("optional oversized cover was not skipped: bytes=%d pages=%d err=%v", len(b), pages, err)
	}
}
