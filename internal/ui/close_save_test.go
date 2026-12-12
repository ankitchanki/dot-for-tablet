//go:build tabletpreview

package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/marks"
)

func typeCloseDraft(t *testing.T, a *App, text string) {
	t.Helper()
	a.cv.SetTool(canvas.Text)
	var r input.Router
	frame := func() {
		var ops op.Ops
		a.cv.Layout(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(), Constraints: layout.Exact(image.Pt(1000, 1600)), Source: r.Source()})
		r.Frame(&ops)
	}
	frame()
	at := f32.Pt(500, 800)
	r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at})
	frame()
	if !a.cv.Editing() {
		t.Fatal("text editor did not start")
	}
	a.cv.Editor().SetText(text)
	if a.doc.Dirty {
		t.Fatal("expected draft not yet committed")
	}
}

func TestTabletClosingTabsSaveActiveTextAndKeepTabsOnFailure(t *testing.T) {
	for _, name := range []string{"left", "right", "page notes", "window"} {
		t.Run(name, func(t *testing.T) {
			a := newKeyApp(t, document.New()).App
			p := newKeyApp(t, document.New()).App
			a.pane, a.paneActive, p.isPane = p, false, true
			target := p
			var closeTab func() bool
			switch name {
			case "left":
				target = a
				p.winTitle = "Untitled — dot!"
				closeTab = a.closeLeftSide
			case "right":
				closeTab = func() bool { a.toggleSplit(); return a.pane == nil }
			case "page notes":
				p.pageNotesParent = a
				closeTab = a.closePageNotes
			case "window":
				closeTab = a.saveWindowForClose
			}
			parent := filepath.Join(t.TempDir(), "parent")
			if err := os.WriteFile(parent, []byte("not a directory"), 0600); err != nil {
				t.Fatal(err)
			}
			target.path = filepath.Join(parent, "target.dott")
			typeCloseDraft(t, target, "Draft typed immediately before close")
			if closeTab() || a.pane != p || a.promote != nil || a.paneActive {
				t.Fatal("a failed save closed the split or changed the selected tab")
			}
			if !target.doc.Dirty || !strings.Contains(a.toast, "Save failed") {
				t.Fatalf("failed write lost draft or visible error: dirty=%t toast=%q", target.doc.Dirty, a.toast)
			}
			if err := os.Remove(parent); err != nil {
				t.Fatal(err)
			}
			if !closeTab() {
				t.Fatalf("retry failed: %q", a.toast)
			}
			saved, err := document.OpenFile(target.path)
			if err != nil {
				t.Fatal(err)
			}
			items := saved.Pages[0].TopLayer().Items
			if len(items) != 1 || items[0].(*document.RawElement).Text() != "Draft typed immediately before close" || target.doc.Dirty {
				t.Fatalf("latest draft was not saved exactly: %v", items)
			}
		})
	}
}

func TestTabletClosingPDFTabKeepsExactReadingState(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newKeyApp(t, document.New()).App
	p := newKeyApp(t, pdfNotebook(t)).App
	p.path = filepath.Join(t.TempDir(), "reading.dott")
	p.cv.RestorePDFView(marks.PDFView{Zoom: 1.37, X: 20, Y: 53})
	var ops op.Ops
	p.cv.Layout(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(), Constraints: layout.Exact(image.Pt(520, 700))})
	want, ok, _ := p.cv.PDFView()
	if !ok || want.Zoom != 1.37 {
		t.Fatalf("reader did not initialize: %+v", want)
	}
	a.pane, a.paneActive, p.isPane = p, true, true
	a.toggleSplit()
	if got := marks.Of(p.path).View; a.pane != nil || got != want {
		t.Fatalf("close stored view %+v, wanted %+v, still open=%v", got, want, a.pane != nil)
	}
	if _, err := os.Stat(p.path); !os.IsNotExist(err) {
		t.Fatal("remembering a clean PDF view must not rewrite the notebook")
	}
}

func TestTabletClosingTabSupersedesOlderBackgroundSave(t *testing.T) {
	a := newKeyApp(t, document.New()).App
	p := newKeyApp(t, document.New()).App
	path := filepath.Join(t.TempDir(), "first.dott")
	p.saving = map[string]bool{path: true}
	oldSnapshot := p.doc.Snapshot()
	writeOld := reserveNotebookSave(path)
	typeCloseDraft(t, p, "latest")
	a.pane = p
	a.toggleSplit()
	if err := writeOld(oldSnapshot); err != errSaveSuperseded {
		t.Fatalf("older write should be superseded, got %v", err)
	}
	onDisk, err := document.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	items := onDisk.Pages[0].TopLayer().Items
	if a.pane != nil || p.path != path || len(items) != 1 || items[0].(*document.RawElement).Text() != "latest" {
		t.Fatal("last edit was not persisted to the pending first-save path")
	}
}
