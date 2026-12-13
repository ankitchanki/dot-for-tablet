package document

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestReadPreviewPageReadOnly(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := t.TempDir()
	filename := filepath.Join(root, "note.dott")
	file, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	doc := New()
	doc.Pages[0].Width = 610
	if err := SaveDott(file, doc, nil); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	p, err := ReadPreviewPage(root, filename)
	if err != nil || p.Width != 610 {
		t.Fatalf("preview: %#v %v", p, err)
	}
	if _, err := os.Stat(assetDir(filename)); !os.IsNotExist(err) {
		t.Fatalf("hover created asset cache: %v", err)
	}
}

func TestReadPreviewPageRejectsAssetOutsideLibrary(t *testing.T) {
	out := filepath.Join(t.TempDir(), "foreign.pdf")
	if err := os.WriteFile(out, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	filename := filepath.Join(root, "note.dott")
	f, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	m, err := z.Create("content.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Write([]byte(`<xournal><page width="600" height="800"><background type="pdf" filename="` + out + `" pageno="1"/><layer/></page></xournal>`)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPreviewPage(root, filename); err == nil {
		t.Fatal("hover loaded background from outside the Library")
	}
}
