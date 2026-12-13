//go:build tabletpreview

package ui

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibraryContentSearchReadsVisibleLocalFormats(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	seed := func(n string, b []byte) libraryContentEntry {
		p := filepath.Join(root, n)
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
		return libraryContentEntry{p, n}
	}
	a := seed("web.html", []byte("<html><head><title>secret keyword</title></head><body><p>Constitution – Māori Study</p><script>secret keyword</script></body></html>"))
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	w, _ := z.Create("content.xml")
	fmt.Fprint(w, `<xournal><page><layer><text>One</text></layer></page><page><layer inkHidden="1"><text>secret keyword</text></layer><layer><text>Constitution overview</text></layer></page></xournal>`)
	w, _ = z.Create("assets/ignored.txt")
	fmt.Fprint(w, "secret keyword")
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	b := seed("chapter.dott", data.Bytes())
	c := seed("handout.pdf", makeLibrarySearchPDF("Constitution article"))
	var embedded bytes.Buffer
	zipOut := zip.NewWriter(&embedded)
	xml, _ := zipOut.Create("content.xml")
	fmt.Fprint(xml, `<xournal><page><layer/></page><page><background type="pdf" filename="assets/scan.pdf" pageno="1"/><layer/></page></xournal>`)
	member, _ := zipOut.Create("assets/scan.pdf")
	member.Write(makeLibrarySearchPDF("Constitution annexure"))
	if err := zipOut.Close(); err != nil {
		t.Fatal(err)
	}
	d := seed("embedded.dott", embedded.Bytes())
	files := []libraryContentEntry{a, b, c, d}
	hits, limited := searchLibraryText(context.Background(), root, "Constitution", files)
	if len(hits) != 4 || limited {
		t.Fatalf("expected HTML, typed notebook, PDF and embedded PDF, got %d, limited=%v", len(hits), limited)
	}
	if hits[0].page != -1 || hits[1].page != 1 || hits[2].page != 0 || hits[3].page != 1 {
		t.Fatalf("incorrect match pages: %d %d %d %d", hits[0].page, hits[1].page, hits[2].page, hits[3].page)
	}
	if h, _ := searchLibraryText(context.Background(), root, "secret keyword", files); len(h) != 0 {
		t.Fatal("searched hidden content")
	}
	if h, _ := searchLibraryText(context.Background(), root, "māori study", files[:1]); len(h) != 1 || !strings.Contains(h[0].snippet, "Māori Study") {
		t.Fatalf("Unicode search failed: %#v", h)
	}
	other := filepath.Join(t.TempDir(), "private.txt")
	if err := os.WriteFile(other, []byte("Constitution"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "outside.txt")
	if err := os.Symlink(other, link); err == nil {
		if h, partial := searchLibraryText(context.Background(), root, "Constitution", []libraryContentEntry{{link, "outside"}}); len(h) > 0 || !partial {
			t.Fatal("searched a symlink outside Library")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if h, p := searchLibraryText(ctx, root, "Constitution", files); len(h) != 0 || !p {
		t.Fatal("did not cancel the search")
	}
}

func makeLibrarySearchPDF(text string) []byte {
	page := fmt.Sprintf("BT /F1 16 Tf 30 100 Td (%s) Tj ET", text)
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(page), page),
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := []int{}
	for i, obj := range objects {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return out.Bytes()
}

func TestLibraryDialogsHandleBack(t *testing.T) {
	a := newSharedApp(t)
	a.home = true
	a.homeUI.contentSearch.open = true
	can := false
	a.homeUI.contentSearch.stop = context.CancelFunc(func() { can = true })
	if a.backDestination() != backLibraryPanel {
		t.Fatal("search Back moved out of Library")
	}
	(backGesture{commit: true}).apply(a, backLibraryPanel)
	if !can || a.homeUI.contentSearch.open || !a.home {
		t.Fatal("Back did not cancel search")
	}
	a.homeUI.folderTools.edit = true
	(backGesture{commit: true}).apply(a, backLibraryPanel)
	if a.homeUI.folderTools.edit || !a.home {
		t.Fatal("Back did not close folder dialog")
	}
}
