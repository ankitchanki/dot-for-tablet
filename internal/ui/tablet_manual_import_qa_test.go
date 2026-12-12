//go:build tabletpreview

package ui

import (
	"bytes"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"dot/internal/document"
	"dot/internal/export"
)

func TestTabletManualSeededHomeContinueEveryFileType(t *testing.T) {
	for _, sz := range []image.Point{image.Pt(1440, 900), image.Pt(820, 1280)} {
		t.Run(sz.String(), func(t *testing.T) {
			k := newPaletteApp(t)
			a := k.App
			a.cfg.SaveDir = t.TempDir()
			a.cfg.HomeTourDone, a.cfg.SearchIntroDone, a.home = true, true, true
			var ops op.Ops
			frame := func() { k.fullFrame(&ops, sz, 1.5) }
			until := func(check func() bool) {
				t.Helper()
				started := time.Now()
				for range 400 {
					frame()
					if check() {
						return
					}
					time.Sleep(time.Millisecond * 10)
				}
				t.Fatalf("transition timed out after %s with path=%q toast=%q", time.Since(started), a.path, a.toast)
			}
			boundAndTap := func(label string) {
				t.Helper()
				var r image.Rectangle
				until(func() bool { r = settingsSemanticBounds(&k.r, label); return !r.Empty() })
				p := r.Min.Add(r.Size().Div(2))
				for i, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
					k.r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 1, Time: time.Duration(i+1) * 16 * time.Millisecond, Position: f32.Pt(float32(p.X), float32(p.Y))})
					frame()
				}
			}
			frame()
			if a.homeUI.geo["open"].Empty() {
				t.Fatal("Import control has no touch bounds")
			}
			var viewed string
			captureStyledHTML(t, &viewed)
			original := a.doc
			a.importTextNote(strings.NewReader(styledHTMLFixture), "History.HTML", a.cfg.Dir(), ".dott")()
			html := viewed
			if filepath.Base(html) != "History.html" || a.doc != original || !a.home {
				t.Fatal("HTML did not open externally to notebook canvas")
			}
			viewed = ""
			a.scanNotes()
			boundAndTap("Continue reading: History")
			until(func() bool { return viewed == html })
			if !a.home || a.doc != original {
				t.Fatal("HTML Home tap replaced editable document")
			}
			got, err := os.ReadFile(viewed)
			if err != nil || !bytes.Contains(got, []byte("<svg")) || !bytes.Contains(got, []byte("<table")) {
				t.Fatal("HTML lost structure", err)
			}

			a.importTextNote(strings.NewReader("## Weather\n\n*editable*"), "Weather.md", a.cfg.Dir(), ".dott")()
			md := a.path
			if filepath.Base(md) != "Weather.dott" || !strings.Contains(textItems(t, a.doc), "editable") {
				t.Fatal("Markdown stopped being editable")
			}
			a.goHome()
			boundAndTap("Continue reading: Weather")
			until(func() bool { return !a.home && a.path == md })
			if !strings.Contains(textItems(t, a.doc), "editable") {
				t.Fatal("Markdown reopen lost text")
			}

			a.goHome()
			var seed bytes.Buffer
			if err := export.PDF(&seed, document.New()); err != nil {
				t.Fatal(err)
			}
			q := documentQueue{files: make(chan sharedDocument, 1)}
			if !q.offer(sharedDocument{io.NopCloser(bytes.NewReader(seed.Bytes())), "Physics.pdf", "application/pdf", false}) {
				t.Fatal("PDF upload queue rejected")
			}
			drainIncoming(t, a, &q)
			until(func() bool { return !a.home && len(a.saving) == 0 })
			pdf := a.path
			if filepath.Base(pdf) != "Physics.dott" || a.doc.Pages[0].Background.Type != "pdf" {
				t.Fatal("PDF import did not create annotation copy")
			}
			a.goHome()
			boundAndTap("Continue reading: Physics")
			until(func() bool { return !a.home && a.path == pdf })
			if a.doc.Pages[0].Background.Type != "pdf" {
				t.Fatal("PDF Home tap lost the PDF paper")
			}
			t.Log("Import touch target present; actual Continue reading touches routed HTML, Markdown and PDF correctly")
		})
	}
}
