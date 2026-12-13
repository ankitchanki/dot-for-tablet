//go:build tabletpreview

package ui

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/marks"
	"dot/internal/settings"
)

func TestTabletReferenceLibrary(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer applyTheme(false, nil)
	dir := t.TempDir()
	cfg := settings.Default()
	cfg.SaveDir = dir
	cfg.TourDone = true
	cfg.HomeTourDone = true
	cfg.SearchIntroDone = true
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	a := &App{cfg: cfg, th: th, home: true}
	applyTheme(true, th)
	h := &a.homeUI
	for i, name := range []string{"Sample Study Syllabus", "History Notebook", "Geography Notebook", "Reading notes", "Reference tables"} {
		ext, tag := ".dott", "study"
		if i == 0 || i == 4 {
			ext, tag = ".pdf", "exam"
		}
		if i == 1 {
			tag = "personal"
		}
		path := filepath.Join(dir, name+ext)
		if err := marks.AddTags(path, tag); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, 240, 312))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		for y := 20; y < 305; y += 12 {
			x, end, col := 10, 229, rgb(0xe6e5e4)
			if ext == ".pdf" {
				x, end, col = 24, 180+y%49, rgb(0x65605a)
			}
			draw.Draw(img, image.Rect(x, y, end, y+1), image.NewUniform(col), image.Point{}, draw.Src)
		}
		n := &noteInfo{path: path, name: name, pdf: ext == ".pdf", pages: 1 + i, mod: time.Now().Add(-time.Hour * time.Duration(i+1)), loaded: true, thumbSize: img.Bounds().Size(), thumb: paint.NewImageOp(img)}
		h.all = append(h.all, n)
		h.notes = append(h.notes, n)
	}
	h.all[3].pages = 9
	a.cfg.AddRecent(h.all[3].path)
	if err := marks.SetPDFView(h.all[3].path, marks.PDFView{Page: 4}); err != nil {
		t.Fatal(err)
	}
	size := image.Pt(1344, 756)
	var o op.Ops
	var router input.Router
	frame := func() {
		o.Reset()
		g := layout.Context{Ops: &o, Constraints: layout.Exact(size), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: router.Source(), Now: time.Now()}
		h.geo = map[string]image.Rectangle{}
		h.list.Axis = layout.Vertical
		h.reference.active = true
		shown, _ := a.notesToShow(h.search.Text())
		a.tabletLibraryReferenceView(g, shown, h.search.Text())
		a.referenceTagPicker(g)
		router.Frame(&o)
	}
	frame()
	if h.geo["search"].Min != image.Pt(257, 20) || h.geo["new"].Max.X != 1319 {
		t.Fatalf("unexpected header: %#v", h.geo)
	}
	if cols, w, gap := referenceGridGeometry(1062, 159, 20); cols != 6 || w != 159 || gap != 20 {
		t.Fatalf("grid %d %d %d", cols, w, gap)
	}
	proof := func(filename string) {
		dir := os.Getenv("DOT_REFERENCE_SNAP")
		if dir == "" {
			return
		}
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Fatal(err)
		}
		defer win.Release()
		win.Frame(&o)
		img := image.NewRGBA(image.Rectangle{Max: size})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, filename))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(x, y float32) {
		p := f32.Pt(x, y)
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		g := layout.Context{Source: router.Source(), Now: time.Now()}
		if !a.tabletLibraryReferenceClicks(g) && !a.tabletHomeActionClicks(g) && !a.libraryFolderClicks(g) {
			a.tagClicks(g)
		}
		frame()
	}
	pinned := h.notes[3]
	ribbon := func(label string) image.Point {
		r := tabletNamedControl(&router, label)
		if r.Empty() {
			t.Fatalf("missing ribbon %q", label)
		}
		return r.Min.Add(r.Size().Div(2))
	}
	pos := ribbon("Pin " + pinned.name)
	click(float32(pos.X), float32(pos.Y))
	if !marks.Of(pinned.path).Pinned || len(h.sel.grid) == 0 || h.sel.grid[0][0] != pinned.path {
		t.Fatal("ribbon did not persist pin or move card to front")
	}
	if pinned.click.Clicked(layout.Context{Source: router.Source()}) {
		t.Fatal("ribbon also opened card")
	}
	if os.Getenv("DOT_REFERENCE_SNAP") != "" {
		prior := accentName
		accentName = "sage"
		applyTheme(true, a.th)
		h.reference.categories = true
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(1240, 630)})
		frame()
		proof("Dot_Tablet_Library_Theme_and_Ribbon.png")
		h.reference.categories = false
		accentName = prior
		applyTheme(true, a.th)
		frame()
	}
	pos = ribbon("Unpin " + pinned.name)
	click(float32(pos.X), float32(pos.Y))
	if marks.Of(pinned.path).Pinned || h.sel.grid[0][0] == pinned.path {
		t.Fatal("ribbon did not restore original unpinned order")
	}
	click(554, 224)
	if h.search.Text() != "#exam" {
		t.Fatalf("tag not routed: %q", h.search.Text())
	}
	click(628, 253)
	if h.search.Text() != "" {
		t.Fatalf("All did not clear tag: %q", h.search.Text())
	}
	if !tabletNamedControl(&router, "Notebooks").Empty() {
		t.Fatal("duplicate Notebooks destination still visible")
	}
	tapLabel := func(label string) {
		t.Helper()
		p := ribbon(label)
		click(float32(p.X), float32(p.Y))
	}
	tapLabel("Categories")
	for _, name := range []string{"Show All folders", "Show Books", "Show Categories"} {
		if tabletNamedControl(&router, name).Empty() {
			t.Fatalf("categories dropdown omitted %s", name)
		}
	}
	tapLabel("Categories")
	tapLabel("More document filters")
	tapLabel("Notebooks")
	if !h.reference.notebooks || len(h.sel.grid) == 0 || len(h.sel.grid[0]) != 3 {
		t.Fatalf("Notebooks filter didn't limit the view to notebooks: %v", h.sel.grid)
	}
	tapLabel("Notebooks")
	click(1270, 113)
	if !h.tabletActions.menu {
		t.Fatal("New action did not open its menu")
	}
}
