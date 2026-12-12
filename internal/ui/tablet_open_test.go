//go:build tabletpreview

package ui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/export"
	inp "dot/internal/input"
	"gioui.org/app"
	"gioui.org/widget/material"
)

func TestTabletOpenWithNames(t *testing.T) {
	for _, tc := range []struct{ name, mime, want string }{
		{"../my.notes.HTM", "text/html", "my.notes.html"},
		{"मेरा.xhtml", "application/xhtml+xml", "मेरा.html"},
		{"cold.HTML", "text/plain", "cold.html"},
		{"notes.MARKDOWN", "text/x-markdown", "notes.md"},
		{"later.md", "text/plain", "later.md"},
		{"", "text/markdown", "Imported document.md"},
		{"later", "text/plain; charset=utf-8", "later.txt"},
		{"..//a.PDF", "application/pdf", "a.pdf"},
		{"b.exe", "text/plain", ""}, {"a.pdf", "text/html", ""}, {"a.md", "application/pdf", ""},
		{"a.apk", "application/vnd.android.package-archive", ""}, {"a.html", "application/octet-stream", ""},
		{"a.md", "*/*", ""}, {"a.ink", "text/plain", ""}, {"web.html", "text/markdown", ""},
	} {
		got, err := sharedName(tc.name, tc.mime)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("name(%q,%q)=%q, %v; want %q", tc.name, tc.mime, got, err, tc.want)
		}
	}
}

type incomingStream struct {
	io.Reader
	closed bool
}

func (s *incomingStream) Close() error { s.closed = true; return nil }

func newSharedApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	a := newApp(new(app.Window), material.NewTheme(), nil, inp.NewProvider(), Options{})
	a.w, a.isPane, a.home = nil, true, true
	a.cfg.SaveDir = t.TempDir()
	return a
}

func drainIncoming(t *testing.T, a *App, q *documentQueue) {
	t.Helper()
	q.poll(a)
	for a.loading != "" {
		select {
		case fn := <-a.results:
			if fn != nil {
				fn()
			}
		case <-time.After(15 * time.Second):
			t.Fatal("pending import never finished")
		}
	}
}

func TestTabletOpenWithColdWarm(t *testing.T) {
	var viewed string
	captureStyledHTML(t, &viewed)
	q := documentQueue{files: make(chan sharedDocument, 2)}
	first := &incomingStream{Reader: strings.NewReader("<h1>Chapter</h1><p>Study &amp; revise</p><script>BAD</script><img src='https://invalid/' />")}
	second := &incomingStream{Reader: strings.NewReader("## Next\n\n**Second**")}
	discarded := &incomingStream{Reader: strings.NewReader("Third")}
	if !q.offer(sharedDocument{first, "Study.htm", "text/html", false}) {
		t.Fatal("lost cold open")
	}
	a := newSharedApp(t)
	a.loading = "restoring"
	q.poll(a)
	if len(q.files) != 1 || first.closed {
		t.Fatal("consumed while loading")
	}
	a.loading = ""
	q.poll(a)
	if !q.offer(sharedDocument{second, "Study.md", "text/markdown", false}) || !q.offer(sharedDocument{discarded, "formula.txt", "text/plain", false}) {
		t.Fatal("lost warm open")
	}
	overflow := &incomingStream{Reader: strings.NewReader("ignored")}
	if q.offer(sharedDocument{overflow, "ignored.txt", "text/plain", false}) || !overflow.closed {
		t.Fatal("overflow descriptor leaked")
	}
	drainIncoming(t, a, &q)
	if !first.closed || !a.home || filepath.Base(viewed) != "Study.html" || a.path != "" || a.doc.Dirty {
		t.Fatalf("HTML did not open in local reader: %s", a.toast)
	}
	got, err := os.ReadFile(viewed)
	if err != nil || !strings.Contains(string(got), "<p>Study &amp; revise</p>") ||
		strings.Contains(string(got), "BAD") || strings.Contains(string(got), "https://invalid/") {
		t.Fatalf("formatted local copy not safe: %v", err)
	}
	a.settingsUI.over = true
	drainIncoming(t, a, &q)
	if !second.closed || a.settingsUI.over || strings.TrimSpace(textItems(t, a.doc)) != "Next\nSecond" || filepath.Base(a.path) != "Study.dott" {
		t.Fatalf("warm Markdown failed %s", a.toast)
	}
	drainIncoming(t, a, &q)
	if !discarded.closed || strings.TrimSpace(textItems(t, a.doc)) != "Third" {
		t.Fatalf("TXT failed: %s", a.toast)
	}
	if a.loading != "" || len(q.files) != 0 {
		t.Fatal("queue did not settle")
	}
}

func TestTabletOpenWithRejected(t *testing.T) {
	a := newSharedApp(t)
	original := a.doc
	q := documentQueue{files: make(chan sharedDocument, 1)}
	for _, c := range []struct{ name, mime, body string }{
		{"bad.html", "text/html", "<script>bad()</script>"},
		{"tooLarge.md", "text/markdown", strings.Repeat("x", maxNoteBytes+1)},
		{"fake.pdf", "application/pdf", "<html>fake</html>"},
		{"binary.txt", "text/plain", "\x00\xff"},
		{"unknown.zip", "text/plain", "test"},
		{"file.pdf", "text/html", "%PDF-1.3"},
	} {
		a.toast = ""
		r := &incomingStream{Reader: strings.NewReader(c.body)}
		q.offer(sharedDocument{r, c.name, c.mime, false})
		drainIncoming(t, a, &q)
		entries, err := os.ReadDir(a.cfg.Dir())
		if err != nil || !r.closed || a.doc != original || len(entries) > 0 || a.toast == "" {
			t.Fatalf("unsafe or silent failure: %s, %q, %v", c.name, a.toast, err)
		}
	}
}

func TestTabletOpenWithPDFAndTXT(t *testing.T) {
	a := newSharedApp(t)
	q := documentQueue{files: make(chan sharedDocument, 1)}
	text := "2 < 3 && **literal** > 1\nKeep <tag>"
	q.offer(sharedDocument{io.NopCloser(strings.NewReader(text)), "math.txt", "text/plain", false})
	drainIncoming(t, a, &q)
	if got := strings.TrimSpace(textItems(t, a.doc)); got != text {
		t.Fatalf("TXT: %q", got)
	}
	var pdf bytes.Buffer
	if err := export.PDF(&pdf, document.New()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		q.offer(sharedDocument{io.NopCloser(bytes.NewReader(pdf.Bytes())), "../Course.PDF", "application/pdf", false})
		drainIncoming(t, a, &q)
		if filepath.Base(a.path) != "Course.dott" || a.doc.Pages[0].Background.Type != "pdf" {
			t.Fatalf("PDF failed: %s %q", a.toast, a.path)
		}
		for len(a.saving) != 0 {
			select {
			case fn := <-a.results:
				if fn != nil {
					fn()
				}
			case <-time.After(10 * time.Second):
				t.Fatal("PDF save did not complete")
			}
		}
	}
}

func TestTabletOpenWithPDFStream(t *testing.T) {
	dir := t.TempDir()
	open := func(s string, limit int64) (string, error) {
		return streamSharedPDF(strings.NewReader(s), dir, "A.pdf", limit)
	}
	if _, err := open("%PDF-abcd", 8); err == nil {
		t.Fatal("accepted oversize PDF")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatal("left oversize file")
	}
	for i, s := range []string{"%PDF-abc", "%PDF-abc", "%PDF-def", "%PDF-def"} {
		path, err := open(s, 8)
		if err != nil || filepath.Base(path) != []string{"A.pdf", "A.pdf", "A 2.pdf", "A 2.pdf"}[i] {
			t.Fatalf("stream %s: %s, %v", s, path, err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != s {
			t.Fatal("wrong PDF")
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatal("unexpected staged file")
	}
}

func TestTabletOpenWithDirtyGuard(t *testing.T) {
	for _, mode := range []string{"save", "changed", "failed"} {
		t.Run(mode, func(t *testing.T) {
			a := newSharedApp(t)
			a.path = filepath.Join(a.cfg.Dir(), "Current.dott")
			a.home = false
			a.doc.Dirty = true
			if mode == "failed" {
				if err := os.Mkdir(a.path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			switched := false
			old := a.doc
			a.switchToImport(func() { switched = true })
			if switched || a.loading == "" || !old.Dirty {
				t.Fatal("synchronous save or premature switch")
			}
			if mode == "changed" {
				old.Edits++
			}
			select {
			case fn := <-a.results:
				fn()
			case <-time.After(10 * time.Second):
				t.Fatal("save timed out")
			}
			if switched != (mode == "save") || old.Dirty == switched || a.loading != "" || a.doc != old {
				t.Fatalf("unsafe switch: %t, %t, %s", switched, old.Dirty, a.toast)
			}
		})
	}
}

func TestTabletOpenWithDuringHomeSave(t *testing.T) {
	a := newSharedApp(t)
	q := documentQueue{files: make(chan sharedDocument, 1)}
	stream := &incomingStream{Reader: strings.NewReader("## Notes")}
	q.offer(sharedDocument{stream, "Notes.md", "text/markdown", false})
	a.homeUI.saving = true
	q.poll(a)
	if stream.closed || a.loading != "" || len(q.files) != 1 {
		t.Fatal("opened during Home save")
	}
	a.homeUI.saving = false
	drainIncoming(t, a, &q)
	if !stream.closed || a.home || filepath.Base(a.path) != "Notes.dott" {
		t.Fatal("lost queued file")
	}
}
