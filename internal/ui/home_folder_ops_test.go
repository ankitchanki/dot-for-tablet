//go:build linux && tabletpreview

package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dot/internal/marks"
)

func TestLibraryFolderMetadataAndSafeRename(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer marks.Load()
	style := marks.FolderStyle{Kind: "book", Tags: "#history, exam", Color: 2, Icon: 4, Symbol: "✦"}
	old, err := storeLibraryFolder(root, root, "", "History", style)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storeLibraryFolder(root, root, "", "History", style); err == nil {
		t.Fatal("duplicate folder creation succeeded")
	}
	if _, err := storeLibraryFolder(root, root, "", "../outside", style); err == nil {
		t.Fatal("escaped root")
	}
	outside := t.TempDir()
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(outside, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := storeLibraryFolder(root, alias, "", "escaped", style); err == nil {
		t.Fatal("symlink escape")
	}
	sub := filepath.Join(old, "Chapters")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(sub, "notes.dott")
	if err := os.WriteFile(p, []byte("do not lose"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := marks.AddTags(p, "chapter"); err != nil {
		t.Fatal(err)
	}
	if m := marks.LibraryMark(root, p); !m.Has("history") || !m.Has("chapter") || !m.Has("exam") {
		t.Fatalf("bad inheritance: %+v", m)
	}
	if m := marks.Of(p); !slices.Equal(m.Tags, []string{"chapter"}) {
		t.Fatalf("folder tags persisted onto the file: %+v", m)
	}
	if err := os.Mkdir(filepath.Join(root, "Exists"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := storeLibraryFolder(root, root, old, "Exists", style); err == nil {
		t.Fatal("overwrote empty directory")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("collision lost original", err)
	}
	next, err := storeLibraryFolder(root, root, old, "Modern History", style)
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(next, "Chapters", "notes.dott")
	if got, err := os.ReadFile(moved); err != nil || string(got) != "do not lose" {
		t.Fatalf("rename content: %q %v", got, err)
	}
	if got := marks.StudyMoveCandidates(p); !slices.Equal(got, []string{moved}) {
		t.Fatalf("missing rename hint: %v", got)
	}
	if err := marks.Load(); err != nil {
		t.Fatal(err)
	}
	m := marks.Of(next).Folder
	if m.Color != 2 || m.Icon != 4 || m.Symbol != "✦" || m.Kind != "book" || m.Tags != "history exam" {
		t.Fatalf("folder style not saved: %#v", m)
	}
	if !marks.LibraryMark(root, moved).Has("exam") || !marks.Of(moved).Has("chapter") {
		t.Fatal("tags did not follow rename")
	}
}
