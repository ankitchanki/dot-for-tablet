//go:build tabletpreview

package ui

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dot/internal/document"
)

func TestReviewedTranscriptRoundTripsAndFindsCorrectPage(t *testing.T) {
	root := t.TempDir()
	d := document.New()
	d.Pages = append(d.Pages, d.Pages[0].Clone())
	d.SetReviewedTranscript(d.Pages[1], "  National parks & protected areas <MP> ")
	if !d.Dirty || d.Edits != 1 {
		t.Fatal("transcript edit did not mark save state")
	}
	d.SetReviewedTranscript(d.Pages[1], "National parks & protected areas <MP>")
	if d.Edits != 1 {
		t.Fatal("no-op changed edit generation")
	}
	for _, ext := range []string{".dott", ".xopp"} {
		path := filepath.Join(root, "notebook"+ext)
		var data bytes.Buffer
		var err error
		if ext == ".dott" {
			err = document.SaveDott(&data, d.Snapshot(), nil)
		} else {
			err = document.Save(&data, d.Snapshot())
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		var loaded *document.Document
		if ext == ".dott" {
			loaded, err = document.LoadDott(data.Bytes(), path)
		} else {
			loaded, err = document.Load(bytes.NewReader(data.Bytes()))
		}
		if err != nil || loaded.Pages[1].ReviewedTranscript != "National parks & protected areas <MP>" {
			t.Fatalf("round-trip: %v", err)
		}
		hits, limited := searchLibraryText(context.Background(), root, "parks & protected", []libraryContentEntry{{path, "test"}})
		if limited || len(hits) != 1 || hits[0].page != 1 || !strings.Contains(hits[0].snippet, "<MP>") {
			t.Fatalf("search: %+v limited=%v", hits, limited)
		}
	}
}
