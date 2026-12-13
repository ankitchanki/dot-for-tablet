//go:build (android && dottablet) || tabletpreview

package ui

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func bookFixture(t *testing.T, files map[string]string) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range files {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return &b
}

func TestTabletBooks(t *testing.T) {
	files := map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="OPS/book.opf"/></rootfiles></container>`,
		"OPS/book.opf":           `<package><manifest><item id="b" href="b.xhtml" media-type="application/xhtml+xml"/><item id="a" href="a.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/><itemref idref="b"/></spine></package>`,
		"OPS/a.xhtml":            `<html><body><h1>First</h1><a href="https://example.org/">Visible</a><script>Untrusted</script><img src="x.png" alt="Picture"></body></html>`,
		"OPS/b.xhtml":            `<h2>Second</h2>`,
		"OPS/x.png":              "\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\x0dIDAT\x08\xd7c\xf8\xcf\xc0\xf0\x1f\x00\x05\x00\x01\xff\x89\x99=\x1d\x00\x00\x00\x00IEND\xaeB\x60\x82",
	}
	out, err := prepareBook(bookFixture(t, files), ".epub")
	s := string(out)
	if err != nil || !strings.Contains(s, "<h1>First</h1>") || !strings.Contains(s, "<h2>Second</h2>") || strings.Index(s, "First") > strings.Index(s, "Second") || !strings.Contains(s, "data:image/png;base64,") || strings.Contains(s, "https://") || strings.Contains(s, "Untrusted") {
		t.Fatalf("EPUB: %s %v", out, err)
	}
	files["META-INF/encryption.xml"] = "<encrypted/>"
	if _, err := prepareBook(bookFixture(t, files), ".epub"); err == nil {
		t.Fatal("accepted encrypted EPUB")
	}
	delete(files, "META-INF/encryption.xml")
	files["../../outside"] = "no"
	if _, err := prepareBook(bookFixture(t, files), ".epub"); err == nil {
		t.Fatal("accepted traversal")
	}
	doc := map[string]string{
		"[Content_Types].xml": "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml",
		"word/document.xml":   `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Notes &amp; things</w:t></w:r></w:p><w:p><w:r><w:t>Hello </w:t><w:br/><w:t>world</w:t></w:r></w:p></w:body></w:document>`,
	}
	out, err = prepareBook(bookFixture(t, doc), ".docx")
	if err != nil || !strings.Contains(string(out), "<h1>Notes &amp; things</h1>") || !strings.Contains(string(out), "<p>Hello <br/>world</p>") {
		t.Fatalf("DOCX: %s %v", out, err)
	}
	doc["word/vbaProject.bin"] = "x"
	if _, err := prepareBook(bookFixture(t, doc), ".docx"); err == nil {
		t.Fatal("accepted macro DOCX")
	}
	for ext, mime := range map[string]string{".epub": "application/epub+zip", ".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document"} {
		if n, err := sharedName("Book"+ext, mime); err != nil || n != "Book"+ext {
			t.Fatalf("MIME: %q %v", n, err)
		}
		if _, err := sharedName("Book.pdf", mime); err == nil {
			t.Fatal("accepted MIME mismatch")
		}
	}
}
