//go:build tabletpreview

package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/settings"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestTabletAppearanceSwatchesRoutePaintAndPersist(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	orig, light := accentName, lightTheme
	defer func() { accentName = orig; applyTheme(light, nil) }()
	a := newKeyApp(t, document.New()).App
	a.cfg.SaveDir = t.TempDir()
	a.cfg.HomeTourDone = true
	a.home = true
	paper := a.doc.Pages[0].Background
	h := &a.homeUI
	h.reference.active = true
	sz := image.Pt(1344, 756)
	var ops op.Ops
	var router input.Router
	frame := func() {
		ops.Reset()
		g := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(), Constraints: layout.Exact(sz)}
		h.geo = map[string]image.Rectangle{}
		h.list.Axis = layout.Vertical
		a.tabletLibraryReferenceView(g, nil, "")
		router.Frame(&ops)
	}
	tap := func(label string) {
		t.Helper()
		bounds := tabletNamedControl(&router, label)
		if bounds.Empty() {
			t.Fatalf("missing %q", label)
		}
		pt := bounds.Min.Add(bounds.Size().Div(2))
		v := f32.Pt(float32(pt.X), float32(pt.Y))
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: v}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: v})
		if !a.tabletLibraryReferenceClicks(C{Source: router.Source(), Now: time.Now()}) {
			t.Fatalf("%q did nothing", label)
		}
		frame()
	}
	accentName = ""
	applyTheme(true, a.th)
	frame()
	type colors struct{ back, side, accent color.NRGBA }
	now := func() colors { return colors{homeBG, previewWell, cAccent} }
	used := map[colors]bool{now(): true}
	var win *headless.Window
	if os.Getenv("DOT_APPEARANCE_SNAP") != "" {
		var err error
		win, err = headless.NewWindow(sz.X, sz.Y)
		if err != nil {
			t.Fatal(err)
		}
		defer win.Release()
	}
	for _, mode := range []string{"Light appearance", "Dark appearance"} {
		tap(mode)
		for i, label := range refAppearanceLabels {
			tap(label)
			got := now()
			if used[got] {
				t.Fatalf("%s in %s uses an identical palette: %v", label, mode, got)
			}
			used[got] = true
			if cfg := settings.Load(); cfg.Accent != refAccents[i] || cfg.Theme != themeName(lightTheme) {
				t.Fatalf("%s did not persist: %s/%s", label, cfg.Accent, cfg.Theme)
			}
			if !reflect.DeepEqual(a.doc.Pages[0].Background, paper) {
				t.Fatal("appearance changed notebook paper")
			}
			if win != nil {
				win.Frame(&ops)
				im := image.NewRGBA(image.Rectangle{Max: sz})
				if err := win.Screenshot(im); err != nil {
					t.Fatal(err)
				}
				if im.At(1260, 490) != color.RGBA(got.back) || im.At(11, 500) != color.RGBA(got.side) {
					t.Fatalf("%s chrome was not painted %v vs %v", label, im.At(1260, 490), got.back)
				}
				if i == 1 && lightTheme {
					f, err := os.Create(filepath.Join(os.Getenv("DOT_APPEARANCE_SNAP"), "Dot_Tablet_Green_Appearance.png"))
					if err != nil {
						t.Fatal(err)
					}
					if err := png.Encode(f, im); err != nil {
						t.Fatal(err)
					}
					if err := f.Close(); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	save := settings.Load()
	accentName = save.Accent
	applyTheme(save.Theme == "light", a.th)
	if lightTheme || accentName != "lavender" {
		t.Fatal("saved appearance did not survive reload")
	}
}
