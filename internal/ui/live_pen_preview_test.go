//go:build tabletpreview

package ui

import (
	"image"
	"slices"
	"testing"

	"dot/internal/document"
	"dot/internal/settings"
)

func TestTabletLivePenPreviewOptInPersistsAndResets(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	saved := setTabletLivePenPreview
	t.Cleanup(func() { setTabletLivePenPreview = saved })
	var calls []bool
	setTabletLivePenPreview = func(on bool) bool { calls = append(calls, on); return true }
	a := newKeyApp(t, document.New()).App
	a.applySettings()
	if a.cfg.LivePenPreview || !a.settingsUI.livePenPreviewAvailable || !slices.Equal(calls, []bool{false}) {
		t.Fatal("preview must be available here but inactive until opt-in")
	}
	var b image.Point
	frame, tap := penDockTestFrames(image.Pt(500, 220), func(g C) {
		a.settingsClicks(g)
		g.Constraints.Min = image.Point{}
		b = a.onOff(g, &a.settingsUI.livePenPreview, "Live pen preview (experimental)").Size
	})
	tap(b.X/2, b.Y/2)
	if !a.cfg.LivePenPreview || !settings.Load().LivePenPreview || !slices.Equal(calls, []bool{false, true}) {
		t.Fatal("toggle did not enable and save exactly once")
	}
	frame()
	if len(calls) != 2 {
		t.Fatal("platform setting polled on idle frame")
	}
	a.resetSettings()
	if a.cfg.LivePenPreview || settings.Load().LivePenPreview || !slices.Equal(calls, []bool{false, true, false}) {
		t.Fatal("Reset settings did not disable the preview")
	}
}
