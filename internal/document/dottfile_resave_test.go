package document

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// Both imported images and PDFs use the same archive asset namespace.
// Reopening an edited notebook must keep those assets' names and bytes.
func TestDottMixedBackgroundAssetsStableAcrossResaves(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	name := filepath.Join(t.TempDir(), "mixed.dott")
	d := NewPDFDocument("", [][2]float32{{500, 600}, {500, 600}, {500, 600}, {500, 600}})
	basenames := []string{"Book.pdf", "Cover.png", "cover.png"}
	payloads := [][]byte{[]byte("sample pdf"), []byte("sample image 1"), []byte("sample image 2")}
	paths := make([]string, len(basenames))
	for i, basename := range basenames {
		paths[i] = filepath.Join(t.TempDir(), basename)
		if err := os.WriteFile(paths[i], payloads[i], 0600); err != nil {
			t.Fatal(err)
		}
	}
	d.Pages[0].Background.PDFPath = paths[0]
	for i, j := range []int{1, 2, 1} {
		d.Pages[i+1].Background = Background{Type: "pixmap", ImagePath: paths[j]}
	}
	var stable []string
	for cycle := range 4 {
		d.Pages[0].Width = 501 + float32(cycle)
		var buf bytes.Buffer
		if err := SaveDott(&buf, d.Snapshot(), nil); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		var entries []string
		for _, f := range zr.File {
			if strings.HasPrefix(f.Name, "assets/") {
				entries = append(entries, f.Name)
			}
		}
		if want := []string{"assets/Book.pdf", "assets/Cover.png", "assets/2-cover.png"}; !slices.Equal(entries, want) {
			t.Fatalf("cycle %d: archive assets = %q, want %q", cycle, entries, want)
		}
		d, err = LoadDott(buf.Bytes(), name)
		if err != nil {
			t.Fatal(err)
		}
		if d.Pages[0].Width != 501+float32(cycle) {
			t.Fatalf("cycle %d: page edit did not survive", cycle)
		}
		opened := []string{d.Pages[0].Background.PDFPath, d.Pages[1].Background.ImagePath, d.Pages[2].Background.ImagePath, d.Pages[3].Background.ImagePath}
		for i, j := range []int{0, 1, 2, 1} {
			raw, err := os.ReadFile(opened[i])
			if err != nil || !bytes.Equal(raw, payloads[j]) {
				t.Fatalf("cycle %d: page %d: incorrect image/PDF asset or error: %v", cycle, i+1, err)
			}
		}
		if cycle == 0 {
			stable = opened
		} else if !slices.Equal(opened, stable) {
			t.Fatalf("cycle %d: extracted asset identity changed", cycle)
		}
	}
}
