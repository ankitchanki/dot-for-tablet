package document

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// A notebook with a large, hard-to-compress PDF payload and two page sizes.
// The reader should only need the ZIP directory and XML on a warm reopen.
func pdfNotebook(t testing.TB, size int) (string, []byte) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	payload := make([]byte, size)
	rand.New(rand.NewSource(27)).Read(payload)
	copy(payload, "%PDF-1.7\n")
	pdf := filepath.Join(dir, "my.pdf")
	if err := os.WriteFile(pdf, payload, 0600); err != nil {
		t.Fatal(err)
	}
	doc := NewPDFDocument(pdf, [][2]float32{{600, 780}, {800, 560}})
	var buf bytes.Buffer
	if err := SaveDott(&buf, doc, nil); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "my.dott")
	if err := os.WriteFile(name, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return name, payload
}

func TestPDFNotebookOpenPaths(t *testing.T) {
	name, want := pdfNotebook(t, 512<<10)
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	check := func(d *Document, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Pages) != 2 || d.Pages[1].Width != 800 || d.Pages[0].Height != 780 || d.Pages[0].Background.PDFPath != d.Pages[1].Background.PDFPath {
			t.Fatal("lost PDF pages or dimensions")
		}
		if content, err := os.ReadFile(d.Pages[0].Background.PDFPath); err != nil || !bytes.Equal(content, want) {
			t.Fatalf("bad embedded PDF: %v", err)
		}
	}
	check(OpenFile(name))
	check(OpenFile(name))
	check(LoadDott(data, name))
	for _, ext := range []string{".ink", ".DOTT", ".xopp"} {
		dst := name + ext
		if err := os.WriteFile(dst, data, 0600); err != nil {
			t.Fatal(err)
		}
		check(OpenFile(dst))
	}
	for _, ext := range []string{".dott", ".ink"} {
		dst := name + ext
		if err := os.WriteFile(dst, []byte("truncated"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenFile(dst); err == nil {
			t.Error("accepted truncated archive")
		}
	}
	var buf bytes.Buffer
	if err := Save(&buf, New()); err != nil {
		t.Fatal(err)
	}
	dst := name + ".xopp"
	if err := os.WriteFile(dst, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if doc, err := OpenFile(dst); err != nil || len(doc.Pages) != 1 {
		t.Fatalf("ordinary xopp: %v", err)
	}
}

func BenchmarkPDFNotebookWarmReopen(b *testing.B) {
	name, _ := pdfNotebook(b, 16<<20)
	if _, err := OpenFile(name); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d, err := OpenFile(name)
		if err != nil || len(d.Pages) != 2 {
			b.Fatalf("reopen: %v", err)
		}
	}
}

type countedZIP struct {
	*bytes.Reader
	total int
}

func (r *countedZIP) ReadAt(b []byte, at int64) (int, error) {
	n, err := r.Reader.ReadAt(b, at)
	r.total += n
	return n, err
}

func TestWarmDottSkipsEmbeddedPDF(t *testing.T) {
	name, _ := pdfNotebook(t, 1<<20)
	if _, err := OpenFile(name); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	r := &countedZIP{Reader: bytes.NewReader(data)}
	if _, err := loadDottReader(r, int64(len(data)), name); err != nil {
		t.Fatal(err)
	}
	if r.total >= len(data)/4 {
		t.Errorf("warm reopen read %d of %d bytes", r.total, len(data))
	}
}
