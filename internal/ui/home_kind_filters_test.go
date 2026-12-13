//go:build tabletpreview

package ui

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dot/internal/pdf"
)

func TestSavedLibraryKindReadsNotebookContent(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	for _, tc := range []struct {
		name, xml string
		want      libraryFileKind
	}{
		{"renamed-pdf.dott", `<xournal><page><background type="solid"/><layer><stroke tool="pen">5 6 7 8</stroke></layer></page></xournal>`, libraryKindInk},
		{"ink-name.dott", `<xournal><page><background type="pdf"/><layer/></page></xournal>`, libraryKindPlainPDF},
		{"unannotated-name.dott", `<xournal><page><background type="pdf"/><layer><text>Review</text></layer></page></xournal>`, libraryKindPDFNotes},
		{"sticky.dott", `<xournal><page><background type="pdf"/><layer><inksticky>Saved note</inksticky></layer></page></xournal>`, libraryKindPDFNotes},
		{"shape-only.dott", `<xournal><page><layer><stroke inkShape="rect" tool="pen">5 6 7 8</stroke></layer></page></xournal>`, libraryKindOther},
		{"highlight-only.dott", `<xournal><page><layer><stroke tool="highlighter">5 6</stroke></layer></page></xournal>`, libraryKindOther},
		{"not-ink.dott", `<xournal><page><layer><stroke tool="pen">not coordinates</stroke></layer></page></xournal>`, libraryKindOther},
		{"not-a-notebook.dott", `<broken><asset>`, libraryKindUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			z := zip.NewWriter(&out)
			w, _ := z.Create("content.xml")
			fmt.Fprint(w, tc.xml)
			asset, _ := z.Create("assets/anything.pdf")
			fmt.Fprint(asset, "must not be read to classify Dot notes")
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, tc.name)
			if err := os.WriteFile(path, out.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			if got := savedNotebookKind(ctx, path); got != tc.want {
				t.Fatalf("kind=%d want %d", got, tc.want)
			}
		})
	}
}

func TestLibraryRawPDFClassifiesMarkupNotNavigationLinks(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"", "Link", "Highlight"} {
		p := filepath.Join(dir, "raw"+sub+".pdf")
		objs := []string{
			"<< /Type /Catalog /Pages 2 0 R >>",
			"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200]",
		}
		if sub != "" {
			objs[2] += " /Annots [4 0 R]"
		}
		objs[2] += " >>"
		if sub != "" {
			objs = append(objs, "<< /Type /Annot /Subtype /"+sub+" /Rect [15 15 120 30] >>")
		}
		var out bytes.Buffer
		out.WriteString("%PDF-1.4\n")
		offs := []int{}
		for i, obj := range objs {
			offs = append(offs, out.Len())
			fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, obj)
		}
		xref := out.Len()
		fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
		for _, n := range offs {
			fmt.Fprintf(&out, "%010d 00000 n \n", n)
		}
		fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
		if err := os.WriteFile(p, out.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		found, sure, pages := pdf.LibraryAnnotationStatus(context.Background(), p, 2)
		if found != (sub == "Highlight") || !sure || pages != 1 {
			t.Fatalf("subtype %s: marked %v complete %v pages %d", sub, found, sure, pages)
		}
	}
}

func TestLibraryKindFilterPreservesPinsAndExcludesStale(t *testing.T) {
	a := newSharedApp(t)
	now := time.Now()
	a.homeUI.fileKinds.filter = libraryKindInk
	a.homeUI.fileKinds.cached = map[string]savedLibraryKind{
		"pin": {now, libraryKindInk}, "plain": {now, libraryKindPlainPDF}, "stale": {now.Add(-time.Second), libraryKindInk},
	}
	list, pins := a.filterBySavedLibraryKind([]*noteInfo{{path: "pin", mod: now}, {path: "plain", mod: now}, {path: "stale", mod: now}}, 1)
	if len(list) != 1 || list[0].path != "pin" || pins != 1 {
		t.Fatal("filter included wrong or stale kinds or lost its pin")
	}
}
