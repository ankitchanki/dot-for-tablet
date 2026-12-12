package document

import (
	"strings"
	"testing"
)

func TestChaptersSnapshotUndoAndMalformedInput(t *testing.T) {
	d := New()
	h := &History{}
	c := Chapter{ID: "chapter", Title: "Chapter", Source: LinkToPage(d.Pages[0])}
	if err := d.EditChapter(h, c, false); err != nil {
		t.Fatal(err)
	}
	child := Chapter{ID: "child", Title: "Subchapter", Source: c.Source, Parent: c.ID}
	if err := d.EditChapter(h, child, false); err != nil {
		t.Fatal(err)
	}
	archived := d.Snapshot()
	if err := d.EditChapter(h, c, true); err != nil {
		t.Fatal(err)
	}
	if len(d.Chapters) != 1 || d.Chapters[0].Parent != "" || len(archived.Chapters) != 2 || archived.Chapters[1].Parent != c.ID {
		t.Fatal("bad remove or corrupted save snapshot")
	}
	if !h.Undo(d) || len(d.Chapters) != 2 || d.Chapters[1] != child || !h.Redo(d) || len(d.Chapters) != 1 {
		t.Fatal("bad undo/redo")
	}
	for _, bad := range []string{
		`[{"id":"a","title":"A","source":"page:1","parent":"missing"}]`,
		`[{"id":"a","title":"A","source":"https://example.com"}]`,
		`[{"id":"a","title":"A","source":"page:1"},{"id":"a","title":"B","source":"page:2"}]`,
		`[{"id":"a","title":"A","source":"page:1","parent":"b"},{"id":"b","title":"B","source":"page:2","parent":"a"}]`,
	} {
		if decodeChapters(strings.NewReader(bad)) != nil {
			t.Fatalf("accepted malformed archive: %s", bad)
		}
	}
}
