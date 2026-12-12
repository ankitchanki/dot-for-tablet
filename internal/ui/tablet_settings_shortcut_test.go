//go:build tabletpreview

package ui

import (
	"image"
	"testing"

	"dot/internal/document"
)

func TestTabletSettingsBesideTheme(t *testing.T) {
	for _, rail := range []bool{false, true} {
		name := "wide"
		w := 208
		if rail {
			name, w = "rail", 42
		}
		t.Run(name, func(t *testing.T) {
			a := newKeyApp(t, document.New()).App
			a.home = true
			var at map[string]image.Rectangle
			_, tap := penDockTestFrames(image.Pt(w, 640), func(gtx C) {
				a.homeClicks(gtx)
				_, at = sideColumn(gtx, a.sideBottom(rail))
			})
			var p image.Point
			if rail {
				theme, gear := at["theme"], at["settings-shortcut"]
				if theme.Empty() || gear.Empty() || theme.Max.Y != gear.Min.Y {
					t.Fatal("Settings and theme aren't adjacent")
				}
				p = gear.Min.Add(gear.Size().Div(2))
			} else {
				r := at["icons"]
				if r.Empty() {
					t.Fatal("toolbar is missing")
				}
				p = r.Min.Add(image.Pt(r.Dx()*3/8, r.Dy()/2))
			}
			tap(p.X, p.Y)
			if a.homePage() != "settings" {
				t.Fatal("tapping the Settings shortcut did not open Settings")
			}
		})
	}
}
