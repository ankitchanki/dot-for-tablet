//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"gioui.org/layout"

	"dot/internal/document"
	"dot/internal/settings"
)

func TestTabletReaderHeaderRetainsPageAndToolAccess(t *testing.T) {
	k := newKeyApp(t, document.New())
	a := k.App
	a.doc.Pages[0].Background.Type = "pdf"
	a.doc.Pages[0].Background.PDFPath = "reader-fixture.pdf"
	var header image.Rectangle
	_, tap := penDockTestFrames(image.Pt(800, 680), func(gtx C) {
		a.handleClicks(gtx)
		if a.tabletReaderCompact(gtx) {
			header = atRect(gtx, layout.NW, layout.Inset{Left: 10, Right: 10, Top: 10}, a.penDockMiniBar)
		}
		if a.showMenu {
			a.menu(gtx)
		}
	})
	if header.Empty() || header.Max.X > 791 || header.Dx() < 775 {
		t.Fatalf("header did not fit viewport: %v", header)
	}
	mid := header.Min.Y + header.Dy()/2
	pageButton := a.readerChrome.pages.Add(header.Min)
	pagePos := pageButton.Min.Add(pageButton.Size().Div(2))
	tap(pagePos.X, pagePos.Y)
	if !a.showPages {
		t.Fatal("Pages was not reachable from compact reader")
	}
	tap(pagePos.X, pagePos.Y)
	tap(header.Max.X-23, mid)
	if !a.showMenu {
		t.Fatal("menu was not reachable from compact reader")
	}
	tap(590, 97)
	if a.showMenu || !a.penDock.fullTools {
		t.Fatal("drawing tools did not open from reader menu")
	}
}

func TestTabletCompactZoomRespectsLockedPosition(t *testing.T) {
	cases := []struct {
		top, left             bool
		dir                   layout.Direction
		topInset, bottomInset int
	}{
		{true, true, layout.NW, 64, 0},
		{true, false, layout.NE, 64, 0},
		{false, true, layout.SW, 0, 64},
		{false, false, layout.SE, 0, 10},
	}
	for _, c := range cases {
		dir, in := compactReaderZoomPosition(settings.TabletLayout{Locked: true, ZoomTop: c.top, ZoomLeft: c.left}, 10)
		if dir != c.dir || int(in.Top) != c.topInset || int(in.Bottom) != c.bottomInset {
			t.Errorf("position top=%v left=%v: %v, %+v", c.top, c.left, dir, in)
		}
	}
}
