package document

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Opening, annotating and re-saving must not turn 1-book.pdf into
// 1-1-book.pdf and extract another copy of the entire book on every open.
func TestDottWarmAfterEditing(t *testing.T) {
	name, payload := pdfNotebook(t, 1<<20)
	d, err := OpenFile(name)
	if err != nil {
		t.Fatal(err)
	}
	path := d.Pages[0].Background.PDFPath
	for i := range 3 {
		d.Pages[0].Width = float32(601 + i)
		var buf bytes.Buffer
		if err := SaveDott(&buf, d.Snapshot(), nil); err != nil {
			t.Fatal(err)
		}
		r := &countedZIP{Reader: bytes.NewReader(buf.Bytes())}
		d, err = loadDottReader(r, int64(buf.Len()), name)
		if err != nil {
			t.Fatal(err)
		}
		if got := d.Pages[0].Background.PDFPath; got != path || d.Pages[0].Width != float32(601+i) {
			t.Fatalf("cache identity or edit lost at %d: %q → %q", i, path, got)
		}
		if r.total >= len(payload)/4 {
			t.Fatalf("re-read embedded document: %d bytes", r.total)
		}
	}
}

func TestDottDistinctAndReplacedAssets(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	name := filepath.Join(t.TempDir(), "book.dott")
	d := NewPDFDocument("", [][2]float32{{500, 600}, {500, 600}, {500, 600}})
	// Old numeric prefixes, same base names from two folders and
	// names which would collide with a generated disambiguator.
	paths := []string{"1-book.pdf", "1-book.pdf", "2-1-book.pdf"}
	data := []string{"first", "other", "third"}
	for i, b := range paths {
		src := filepath.Join(t.TempDir(), b)
		if err := os.WriteFile(src, []byte(data[i]), 0600); err != nil {
			t.Fatal(err)
		}
		d.Pages[i].Background.PDFPath = src
	}
	cycle := func(doc *Document) *Document {
		t.Helper()
		var buf bytes.Buffer
		if err := SaveDott(&buf, doc, nil); err != nil {
			t.Fatal(err)
		}
		next, err := LoadDott(buf.Bytes(), name)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range next.Pages {
			if got, err := os.ReadFile(p.Background.PDFPath); err != nil || string(got) != data[i] {
				t.Fatalf("asset %d: got %q, %v", i, got, err)
			}
		}
		return next
	}
	d1 := cycle(d)
	d2 := cycle(d1)
	for i, p := range d1.Pages {
		if p.Background.PDFPath != d2.Pages[i].Background.PDFPath {
			t.Fatal("renamed on re-save")
		}
	}
	data[0] = "newer"
	if err := os.WriteFile(d.Pages[0].Background.PDFPath, []byte(data[0]), 0600); err != nil {
		t.Fatal(err)
	}
	d3 := cycle(d)
	if d3.Pages[0].Background.PDFPath == d1.Pages[0].Background.PDFPath {
		t.Fatal("same-size replacement kept old renderer identity")
	}
}
