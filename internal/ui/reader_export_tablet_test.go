//go:build tabletpreview

package ui

import (
	"image"
	"slices"
	"testing"

	"dot/internal/document"
	"dot/internal/settings"
	"gioui.org/io/input"
)

func TestTabletReaderOneExportChooserPersistsFavorites(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newKeyApp(t, document.New()).App
	a.showMenu = true
	r := new(input.Router)
	frame, tap := penDockTestFramesWithRouter(r, image.Pt(355, 600), func(gtx C) {
		a.handleClicks(gtx)
		if a.showMenu {
			a.menuCard(gtx)
		}
	})
	tapButton := func(name string) {
		t.Helper()
		b := tabletNamedControl(r, name)
		if b.Empty() {
			t.Fatalf("%s is not accessible", name)
		}
		at := b.Min.Add(b.Size().Div(2))
		tap(at.X, at.Y)
	}
	a.readerExportUI.entry.Click()
	frame()
	if !a.readerExportOpen() {
		t.Fatal("single export action did not open chooser")
	}
	for _, label := range []string{"Export PDF", "Export PNG", "Export Markdown", "Export HTML", "Export PNG ZIP"} {
		if tabletNamedControl(r, label).Empty() {
			t.Fatalf("missing format %q", label)
		}
	}
	tapButton("Star PDF")
	tapButton("Star Markdown")
	a.readerExportUI.favs.Click()
	frame()
	want := []int{readerFormatPDF, readerFormatMarkdown}
	if !a.cfg.ReaderExportFavorites || !slices.Equal(readerVisibleFormats(a.cfg.ReaderExportStars, true), want) || !tabletNamedControl(r, "Export HTML").Empty() {
		t.Fatalf("favorites filter mismatch: %08b", a.cfg.ReaderExportStars)
	}
	persisted := settings.Load()
	if !persisted.ReaderExportFavorites || persisted.ReaderExportStars != a.cfg.ReaderExportStars {
		t.Fatal("favorites preference not persisted")
	}
	a.readerExportUI.all.Click()
	frame()
	if tabletNamedControl(r, "Export HTML").Empty() {
		t.Fatal("all formats should restore previously hidden choices")
	}
	tapButton("Export PDF")
	if a.showMenu || a.readerExportOpen() || !a.exportUI.on {
		t.Fatal("PDF did not open original export dialog")
	}
}

func TestTabletReaderHeaderMovesSearchWithoutMovingPages(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newKeyApp(t, document.New()).App
	a.cfg.PenDock = true
	a.path = "/tmp/Very long notebook title for cramped tablet popovers.dott"
	render := func(w int) *input.Router {
		t.Helper()
		r := new(input.Router)
		penDockTestFramesWithRouter(r, image.Pt(w, 150), func(gtx C) {
			a.handleClicks(gtx)
			a.penDockMiniBar(gtx)
		})
		return r
	}
	r := render(620)
	search, pages, more := tabletNamedControl(r, "Search"), tabletNamedControl(r, "Pages"), tabletNamedControl(r, "More reader actions")
	if search.Empty() || pages.Empty() || more.Empty() || more.Max.X > 620 || pages.Min.X <= search.Min.X || more.Min.X <= pages.Min.X {
		t.Fatalf("incorrect order or clipped header: %v %v %v", search, pages, more)
	}
	r = render(275)
	if !tabletNamedControl(r, "Search").Empty() || a.readerHeaderAvailable() || tabletNamedControl(r, "Pages").Empty() {
		t.Fatal("narrow compact header must leave Pages and More accessible")
	}
}

func TestTabletReaderNewSplitDefaultsToEqualPanes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newKeyApp(t, document.New()).App
	a.splitFrac = .7 // previously closed after a manual resize
	a.toggleSplit()
	if a.pane == nil || a.splitFrac != .5 {
		t.Fatalf("split did not start 50:50: %v", a.splitFrac)
	}
	a.splitFrac = .63
	a.toggleSplit()
	if a.pane != nil || a.splitFrac != .63 {
		t.Fatal("close reset the committed split before it reopened")
	}
	a.toggleSplit()
	if a.pane == nil || a.splitFrac != .5 {
		t.Fatal("reopened split is not centered")
	}
}
