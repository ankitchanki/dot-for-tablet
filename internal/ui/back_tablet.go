//go:build android || tabletpreview

package ui

import "dot/internal/document"

type backRoute uint8

const (
	backSystem backRoute = iota
	backHome
	backNotebook
	backSettings
	backRecall
	backStudy
	backFeatureGuide
)

// Settings has two real destinations. Other screens keep Android's
// normal Back, including cross-task and back-to-launcher previews.
func (a *App) backDestination() backRoute {
	if a.featureGuide.open || a.pane != nil && a.pane.featureGuide.open {
		return backFeatureGuide
	}
	if a.recall.mode != recallOff && !a.home {
		return backRecall
	}
	s := &a.studyLinks
	if !a.home && !a.isPane && a.loading == "" && !a.showMenu && !a.showHelp &&
		!a.settingsUI.over && !a.exportUI.on && !a.paletteUI.on && !a.linkUI.on && !a.tourUI.on && !a.penDock.guide &&
		(s.ocr.stage != 0 || s.composer || s.preview.mark.Item != nil || len(s.history) > 0) {
		return backStudy
	}
	if a.pane != nil || a.isPane || a.loading != "" || a.showHelp || a.paletteUI.on || a.exportUI.on || a.linkUI.on || a.tourUI.on {
		return backSystem
	}
	if a.penDock.guide {
		return backSettings
	}
	if a.home && a.homePage() == "settings" {
		return backHome
	}
	if !a.home && a.settingsUI.over {
		return backNotebook
	}
	return backSystem
}

type backGesture struct {
	token    int32
	progress float32 // signed: right-edge swipes reveal from the right
	commit   bool
}

func (g *backGesture) reset() { *g = backGesture{token: g.token + 1} }

func (g *backGesture) change(token int32, p float32, commit bool) bool {
	if token == 0 || token != g.token || g.commit {
		return false
	}
	g.progress, g.commit = max(-1, min(1, p)), commit
	return true
}

func (g backGesture) apply(a *App, route backRoute) {
	a.backShift, a.guideShift = 0, 0
	if route == backSystem || route != a.backDestination() {
		return
	}
	if !g.commit {
		if !motionOff && route != backRecall && route != backStudy && route != backFeatureGuide {
			if route == backSettings {
				a.guideShift = g.progress
			} else {
				a.backShift = g.progress
			}
		}
		return
	}
	switch route {
	case backHome:
		a.leavePages()
	case backNotebook:
		a.settingsUI.over = false
	case backSettings:
		a.penDock.guide = false
	case backFeatureGuide:
		if a.featureGuide.open {
			a.featureGuide.open = false
		} else if a.pane != nil {
			a.pane.featureGuide.open = false
		}
	case backRecall:
		a.recall.closing = true
	case backStudy:
		s := &a.studyLinks
		switch {
		case s.ocr.stage != 0:
			s.ocr.close()
		case s.composer:
			s.composer, s.placing, s.working = false, false, false
			s.dismiss()
		case s.preview.mark.Item != nil:
			s.dismiss()
		default:
			a.studyOpen(document.StudyLink{}, true)
		}
	}
}
