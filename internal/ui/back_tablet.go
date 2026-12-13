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
	backPenDock
	backRename
	backReaderExport
	backLibraryPanel
	backStudyPlanner
	backQuickTools
	backReaderPanel
	backReaderLibrary
	backReaderPopover
)

// Register app-owned destinations only. Android retains its native Back
// or cross-task preview whenever the current screen owns no return route.
func (a *App) backDestination() backRoute {
	if a.tabletRadialOpen() {
		return backQuickTools
	}
	if a.readerDisplayOpen() || a.readerLayersOpen() || a.pane != nil && (a.pane.readerDisplayOpen() || a.pane.readerLayersOpen()) {
		return backReaderPanel
	}
	if a.studyPlannerOpen() {
		return backStudyPlanner
	}
	if a.readerExportOpen() || a.pane != nil && a.pane.readerExportOpen() {
		return backReaderExport
	}
	if a.homeLibraryPanelOpen() {
		return backLibraryPanel
	}
	if a.tabletRenameOpen() || a.pane != nil && a.pane.tabletRenameOpen() {
		return backRename
	}
	if a.featureGuide.open || a.pane != nil && a.pane.featureGuide.open {
		return backFeatureGuide
	}
	if a.penDock.wheel.open || a.penDock.writing.visible || a.pane != nil && (a.pane.penDock.wheel.open || a.pane.penDock.writing.visible) {
		return backPenDock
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
	if a.readerBackEligible() {
		if a.showPages || a.showMenu || a.showSetup || a.showStyle {
			return backReaderPopover
		}
		if a.homeUI.sig != 0 && a.path != "" {
			return backReaderLibrary
		}
	}
	return backSystem
}

func readerBackOwnsDocument(route backRoute) bool {
	return route == backReaderLibrary || route == backReaderPopover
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
		a.readerBack.reset()
		return
	}
	if readerBackOwnsDocument(route) {
		if !g.commit && !motionOff && g.progress != 0 {
			a.readerBack.route, a.readerBack.progress = route, g.progress
			return
		}
		a.readerBack.reset()
		if g.commit {
			switch route {
			case backReaderLibrary:
				a.goHome()
			case backReaderPopover:
				a.showPages, a.showMenu, a.showSetup, a.showStyle = false, false, false, false
			}
		}
		return
	}
	a.readerBack.reset()
	if !g.commit {
		if !motionOff && route != backRecall && route != backStudy && route != backFeatureGuide && route != backPenDock && route != backRename && route != backReaderExport && route != backLibraryPanel && route != backStudyPlanner && route != backQuickTools && route != backReaderPanel {
			if route == backSettings {
				a.guideShift = g.progress
			} else {
				a.backShift = g.progress
			}
		}
		return
	}
	switch route {
	case backReaderPanel:
		for _, p := range []*App{a, a.pane} {
			if p != nil {
				p.closeReaderLayers()
				p.closeReaderDisplay()
			}
		}
	case backQuickTools:
		a.tabletRadialClose()
	case backStudyPlanner:
		a.closeStudyPlanner()
	case backReaderExport:
		a.readerCloseExportChooser()
		if a.pane != nil {
			a.pane.readerCloseExportChooser()
		}
	case backLibraryPanel:
		a.closeHomeLibraryPanel()
	case backRename:
		a.tabletRenameClose()
		if a.pane != nil {
			a.pane.tabletRenameClose()
		}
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
	case backPenDock:
		p := &a.penDock
		if !p.wheel.open && !p.writing.visible && a.pane != nil {
			p = &a.pane.penDock
		}
		if p.writing.visible {
			p.writing.dismiss()
		} else {
			p.wheel.back()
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
