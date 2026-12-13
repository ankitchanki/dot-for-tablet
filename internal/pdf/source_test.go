package pdf

import (
	"fmt"
	"image"
	"os"
	"strings"
	"testing"
)

func TestTabletFileBackedReadAndRelease(t *testing.T) {
	if !tabletFilePDF {
		t.Skip("tablet only")
	}
	small := tinyPDF(t)
	if req, f, err := openSource(small, true); err != nil || f != nil || req.File == nil {
		t.Fatalf("small open: %v,%v", f, err)
	}
	large := paddedPDF(t, small)
	Trim(nil, 0)
	defer Trim(nil, 0)
	for i := 0; i < 3; i++ {
		if sizes, err := PageSizes(large); err != nil || len(sizes) != 1 || sizes[0] != [2]float32{300, 200} {
			t.Fatalf("page sizes: %v, %v", sizes, err)
		}
		f := eng.files[large]
		if f == nil {
			t.Fatal("large PDF was not streamed")
		}
		if img, err := Render(large, 0, 72); err != nil || img.Bounds().Size() != image.Pt(300, 200) {
			t.Fatalf("render: %v", err)
		}
		if !Trim(nil, 0) {
			t.Fatal("engine didn't trim")
		}
		if _, err := f.Stat(); err == nil {
			t.Fatal("source file leaked after trim")
		}
	}
}

func paddedPDF(t *testing.T, valid string) string {
	t.Helper()
	data, err := os.ReadFile(valid)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/large.pdf"
	// PDFium accepts the underlying valid xref after a long comment at the
	// end; actual scanned fixtures are covered by the integration tests.
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(9 << 20); err != nil {
		t.Fatal(err)
	}
	// Repeat the valid startxref near EOF without shifting original objects.
	for i := len(data) - 1; i >= 0; i-- {
		if i+9 < len(data) && string(data[i:i+9]) == "startxref" {
			if _, err = f.WriteAt(data[i:], 9<<20-int64(len(data)-i)); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestZeroPagePDFReturnsAnError(t *testing.T) {
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	left := b.Len()
	b.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	right := b.Len()
	b.WriteString("2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n")
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 3\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \ntrailer\n<< /Size 3 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", left, right, xref)
	p := t.TempDir() + "/empty-pages.pdf"
	if err := os.WriteFile(p, []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}
	defer Trim(nil, 0)
	for i := 0; i < 3; i++ {
		if sizes, err := PageSizes(p); err == nil || len(sizes) != 0 {
			t.Fatalf("zero-page PDF was accepted: %v %v", sizes, err)
		}
	}
	if _, ok := eng.docs[p]; ok {
		t.Fatal("zero-page PDF was kept in engine")
	}
}
