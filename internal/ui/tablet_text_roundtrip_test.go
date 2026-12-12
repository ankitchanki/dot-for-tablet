//go:build tabletpreview

package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestTabletTextRoundTrip(t *testing.T) {
	const md = "# Notes & Facts\n\nAlpha  \nBeta\n\n* North\n* South\n\n## Literal\n\n`<script>`"
	d, err := readTextNote(strings.NewReader(md), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".html", ".md"} {
		first := typedNotes(d, "Notes", ext)
		if !bytes.Contains(first, []byte("&lt;script&gt;")) || !bytes.Contains(first, []byte("• North")) {
			t.Fatalf("%s lost literal or list text: %s", ext, first)
		}
		reopened, err := readTextNote(bytes.NewReader(first), ext == ".md")
		if err != nil {
			t.Fatal(err)
		}
		if again := typedNotes(reopened, "Notes", ext); !bytes.Equal(first, again) {
			t.Fatalf("unstable %s export after reopening: %s then %s", ext, first, again)
		}
	}
}
