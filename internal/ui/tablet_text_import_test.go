//go:build tabletpreview

package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/widget/material"

	"dot/internal/document"
	inp "dot/internal/input"
)

func textItems(t *testing.T, d *document.Document) string {
	t.Helper()
	var b strings.Builder
	for _, p := range d.Pages {
		for _, it := range p.Layers[0].Items {
			el, ok := it.(*document.RawElement)
			if !ok || el.Name != "text" {
				t.Fatal("not an editable note")
			}
			if el.Float("y") < 0 || document.RawBox(el).Max.Y > p.Height {
				t.Fatal("off the page")
			}
			b.WriteString(el.Text() + "\n")
		}
	}
	return b.String()
}

func TestTabletReadableNotes(t *testing.T) {
	for _, tc := range []struct {
		src  string
		md   bool
		want []string
	}{
		{"\ufeff## Overview\r\n\r\nA **bold** [label](https://example.org).\n\n- First\n- Second\n\n3. Three\n4. Four\n\n```go\nif a < b {\n  ok()\n}\n```\n", true,
			[]string{"Overview", "A bold label.", "• First", "• Second", "3. Three", "4. Four", "if a < b {\n  ok()\n}"}},
		{"<html><head><title>omit</title></head><h2>Overview</h2><style>omit</style><script>omit</script><p> A <b>bold</b> <a href='https://example.org'>label</a>.<br>Next &amp; final</p><div hidden>omit</div><iframe src='file://omit'>omit</iframe><img src='https://example.org/omit'><ul><li>First</li><li>Second</li></ul><table><tr><td>A</td><td>B</td></tr></table><pre>one\n  two</pre></html>", false,
			[]string{"Overview", "A bold label.\nNext & final", "• First", "• Second", "A | B", "one\n  two"}},
	} {
		d, err := readTextNote(strings.NewReader(tc.src), tc.md)
		if err != nil {
			t.Fatal(err)
		}
		got := textItems(t, d)
		for _, s := range tc.want {
			if !strings.Contains(got, s) {
				t.Errorf("missing %q in %q", s, got)
			}
		}
		for _, s := range []string{"##", "**", "<h2>", "<p>", "omit", "https://", "```"} {
			if strings.Contains(got, s) {
				t.Errorf("unwanted %q in %q", s, got)
			}
		}
		if h := d.Pages[0].Layers[0].Items[0].(*document.RawElement); h.Attr("inkHeading") != "2" || h.Attr("font") != "Sans Bold" {
			t.Fatal("missing heading")
		}
	}
}

func TestTabletImportRejectsInvalid(t *testing.T) {
	for _, s := range []string{"", "\xff", "\x00x", "%PDF-1.5", "<script>oops</script>", strings.Repeat("a", maxNoteBytes+1)} {
		if _, err := readTextNote(strings.NewReader(s), false); err == nil {
			t.Fatal("accepted invalid file")
		}
	}
	r := bytes.NewBufferString("old notebook")
	if cb := new(App).importTextNote(r, "x.dott", t.TempDir(), ".dott"); cb != nil || r.String() != "old notebook" {
		t.Fatal("consumed notebook stream")
	}
}

func TestTabletImportPickerResult(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("DOT_SERVER_URL", "http://127.0.0.1:9")
	dir := t.TempDir()
	a := newApp(new(app.Window), material.NewTheme(), nil, inp.NewProvider(), Options{})
	a.w, a.isPane, a.home = nil, true, true
	a.cfg.SaveDir = dir
	if err := os.WriteFile(filepath.Join(dir, "Notes.dott"), []byte("keep me"), 0644); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("é界न", 2100)
	for i, name := range []string{"../Notes.MD", "Notes.Markdown", "Notes.htm", "Notes.HTML"} {
		src := "<h2>Heading</h2><p>" + long + "</p>"
		if i < 2 {
			src = "## Heading\n\n" + long
		}
		r := strings.NewReader(src)
		a.async(func() func() { return a.importTextNote(r, name, dir, ".dott") })
		select {
		case f := <-a.results:
			if f == nil {
				t.Fatal("not handled")
			}
			f()
		case <-time.After(10 * time.Second):
			t.Fatal("worker timed out")
		}
		if a.home || filepath.Dir(a.path) != dir || len(a.doc.Pages) < 2 || a.doc.Dirty {
			t.Fatalf("didn't open: %q, %q", a.path, a.toast)
		}
		if a.path != filepath.Join(dir, []string{"Notes 2.dott", "Notes 3.dott", "Notes 4.dott", "Notes 5.dott"}[i]) {
			t.Fatal("unexpected name", a.path)
		}
		d, err := document.OpenFile(a.path)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.ReplaceAll(textItems(t, d), "\n", ""); got != "Heading"+long {
			t.Fatal("text changed or truncated")
		}
	}
	old := a.doc
	a.importTextNote(strings.NewReader("\x00"), "bad.md", dir, ".dott")()
	if old != a.doc || !strings.Contains(a.toast, "Couldn't import") {
		t.Fatal("missing feedback")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "Notes.dott")); string(got) != "keep me" {
		t.Fatal("overwrote original")
	}
}
