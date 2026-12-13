//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"

	"dot/internal/document"
	"dot/internal/marks"
)

func TestTabletOpenTitleRenamesCopyAndMetadata(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newSharedApp(t)
	a.home = false
	root := a.cfg.Dir()
	old, dst := filepath.Join(root, "Plan.dott"), filepath.Join(root, "Revised.dott")
	d := document.New()
	var b bytes.Buffer
	if err := document.SaveDott(&b, d, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	a.setDocument(d, old)
	if err := marks.SetSourceKind(old, "MD"); err != nil {
		t.Fatal(err)
	}
	if kind := a.tabletDocumentKind(); kind != "MD" {
		t.Fatalf("format badge %q", kind)
	}
	_, tap := penDockTestFrames(image.Pt(420, 260), func(gtx C) {
		gtx.Constraints.Min = image.Point{}
		a.tabletTitle(gtx)
		a.tabletTitleDialog(gtx)
	})
	tap(30, 14)
	if !a.tabletRenameOpen() || a.tabletTitleUI.editor.Text() != "Plan" {
		t.Fatal("title tap did not open rename")
	}
	oldEdited := d.Edits
	if err := a.renameTabletDocument(old, "Revised.dott"); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(b.Bytes(), actual) || a.path != dst || a.doc != d || d.Edits != oldEdited || a.cfg.Recent[0] != dst || marks.Of(dst).SourceKind != "MD" {
		t.Fatalf("data or state changed: %s %v", a.path, err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old file remains: %v", err)
	}
	if a.tabletDocumentKind() != "MD" {
		t.Fatal("origin badge lost")
	}
	d.Pages[0].Background.Type = "pdf"
	if a.tabletDocumentKind() != "PDF" {
		t.Fatal("PDF badge should take precedence")
	}
}

func TestTabletRenameCopyRejectsCollisionAndKeepsExternalPDF(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newSharedApp(t)
	a.home = false
	root := a.cfg.Dir()
	old, other := filepath.Join(root, "Science.xopp"), filepath.Join(root, "Occupied.xopp")
	original := filepath.Join(t.TempDir(), "Science.pdf")
	for p, v := range map[string]string{old: "note", other: "existing", old + ".bg.pdf": "copy", original: "original"} {
		if err := os.WriteFile(p, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a.path = old
	a.doc.Pages[0].Background.PDFPath = old + ".bg.pdf"
	if err := a.renameTabletDocument(old, "Occupied"); err == nil {
		t.Fatal("replace existing")
	}
	if err := a.renameTabletDocument(old, "../bad"); err == nil {
		t.Fatal("accept path")
	}
	if err := a.renameTabletDocument(old, "Review"); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "Review.xopp")
	for p, v := range map[string]string{want: "note", other: "existing", want + ".bg.pdf": "copy", original: "original"} {
		if got, err := os.ReadFile(p); err != nil || string(got) != v {
			t.Fatalf("bad %s: %q %v", p, got, err)
		}
	}
	if a.doc.Pages[0].Background.PDFPath != want+".bg.pdf" {
		t.Fatal("attached PDF path did not follow the notebook")
	}
}

func TestTabletHTMLRenameUpdatesPrivateCopyAndRecents(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newSharedApp(t)
	old := filepath.Join(a.cfg.Dir(), "Page.html")
	dst, err := renamedTabletPath(old, "रेखाचित्र")
	if err != nil {
		t.Fatal(err)
	}
	a.cfg.AddRecent(old)
	if err := os.WriteFile(old, []byte("<h1>Saved</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := renameTabletCopy(old, dst); err != nil {
		t.Fatal(err)
	}
	htmlRenameQueue.admit <- struct{}{}
	htmlRenameQueue.result <- [2]string{old, dst}
	a.drainTabletHTMLRenames()
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "<h1>Saved</h1>" || a.cfg.Recent[0] != dst {
		t.Fatalf("HTML state: %s %v", got, err)
	}
}
