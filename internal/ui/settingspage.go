package ui

import (
	"fmt"
	"image"
	"slices"
	"time"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/canvas"
	"dot/internal/settings"
	"dot/internal/update"
)

// The Settings page, beside Home's sidebar (or in a panel over the notebook
// it was opened from, see settingsOver). Everything takes effect at
// once and is kept.

var gSettings = iconGlyph(icons.ActionSettings)

type settingsState struct {
	on          bool // the page on Home
	over        bool // the panel over a notebook
	list        widget.List
	sectionList widget.List
	sections    [10]widget.Clickable
	section     int
	split       bool
	hover       settingsHoverState

	// Keep measured geometry, never recorded controls or input handlers.
	measure settingsMeasure

	// Gio caches rasterized icons by size and colour on each icon instance.
	// Keep them per Settings view instead of re-decoding on every scroll frame.
	icons struct{ palette, folder, save, bell, camera glyph }

	dimmer, close widget.Clickable // the panel's

	dark, light, recent, byName, dott, xopp widget.Clickable
	saves                                   [len(autosaves)]widget.Clickable
	motion, hint, updates                   widget.Bool
	folder, reveal, page                    widget.Clickable
	picture                                 widget.Clickable
	keys, tour, check, github, reset        widget.Clickable
	accents                                 []widget.Clickable
	sizes, cards                            [3]widget.Clickable
	startHome, startLast                    widget.Clickable
	sessionSummary                          widget.Bool
	eraseWhole, erasePrecise                widget.Clickable
	penDot, penCross                        widget.Clickable
	livePenPreview                          widget.Bool
	livePenPreviewAvailable                 bool
	art, labels, askTrash, keepButtons      widget.Bool
	backup, verifyBackup, clearRecent       widget.Clickable
	privateNote                             widget.Clickable
	backing, verifyingBackup                bool      // a backup is being made
	library                                 string    // "15 files, 120 MB. "
	resetBy                                 time.Time // until then, a second click resets
	saved                                   penPrefs  // what's on disk

	// A row the search palette asked for: scrolled to and lit up for a moment.
	find   string
	findAt time.Time
	findY  int  // where the row is in the page, from the last frame
	jump   bool // scroll to it once it has been measured
}

type settingsRowID struct{ group, name string }

type settingsMeasure struct {
	key    settingsMeasureKey
	groups map[string]image.Point
	rows   map[settingsRowID]int
	height int
}

// Content and controls that can change a group's height independently of
// the available width. The colours and on/off states do not change layout.
type settingsMeasureKey struct {
	width, section                        int
	metric                                unit.Metric
	check, backup, verify, library, reset string
	page                                  settings.PageTemplate
	toolbarRows, stylusRows               int
	recent, penDock, hardwareHints        bool
}

// findGlow is how long a row found with the palette stays lit.
const findGlow = 2500 * time.Millisecond

// penPrefs are the writing settings, which the pen panel changes too.
type penPrefs struct {
	sens, smooth        float32
	taper, snap, hlSnap bool
	sketch              bool
	erase               canvas.EraserMode
}

func (a *App) penPrefs() penPrefs {
	return penPrefs{a.cv.Ink.Sensitivity, a.cv.Ink.Smoothing, a.cv.Ink.Taper, a.cv.SnapShapes, a.cv.HighlightSnap, a.cv.Sketch, a.cv.EraserMode}
}

// autosaves are the choices of how often a notebook is saved, in seconds.
var autosaves = [...]int{10, 20, 60}

// autosaveEvery is how often an open notebook saves itself.
func (a *App) autosaveEvery() time.Duration {
	if a.cfg.AutosaveSecs > 0 {
		return time.Duration(a.cfg.AutosaveSecs) * time.Second
	}
	return 20 * time.Second
}

func (a *App) openSettings() {
	s := &a.settingsUI
	if a.home {
		a.leavePages()
		s.on = true
	} else { // the notebook stays; nothing under the panel keeps the keyboard
		a.cv.FinishText()
		a.dropFind()
		a.showMenu, a.showStyle, a.showHelp = false, false, false
		s.over = true
	}
	s.resetBy, s.saved = time.Time{}, a.penPrefs()
	s.hover = settingsHoverState{}
	if touchUI {
		// Position alone leaves the previous fling alive. A fresh visit
		// (or a palette jump) must not inherit momentum from a closed page.
		s.list, s.sectionList = widget.List{}, widget.List{}
	} else {
		s.list.Position = layout.Position{}
	}
	a.measureLibrary()
}

// uiSizes are the sizes the interface can be, in % (bigger on a tablet).
var uiSizes = interfaceSizes

// tabletSkips are settings a tablet doesn't have: no folder to show or
// pick, no hover for buttons to hide behind, no pointer, no keyboard.
var tabletSkips = map[string]bool{"Notebook folder": true, "Keep buttons in view": true, "Pen pointer": true,
	"Focus mode reminder": true, "Keyboard shortcuts": true, "Background drawing": true}

func tabletSettingHidden(name string) bool {
	if name == "Keyboard shortcuts" {
		return !hardwareShortcutUI()
	}
	return tabletSkips[name]
}

func (a *App) settingsClicks(gtx C) {
	s := &a.settingsUI
	if touchUI && s.split {
		for i := range s.sections {
			if s.sections[i].Clicked(gtx) && s.section != i {
				s.section, s.list, s.jump = i, widget.List{}, false
				s.find = ""
			}
		}
	}

	keep := func() { settings.Save(a.collectSettings()) }
	if touchUI {
		if s.sessionSummary.Update(gtx) {
			a.setTabletSessionSummary(s.sessionSummary.Value)
			keep()
		} else {
			s.sessionSummary.Value = a.cfg.TabletSessionSummary
		}
		if a.featureGuide.settingsOpen.Clicked(gtx) {
			a.openTabletFeatureGuide()
		}
		a.penDockSettingsClicks(gtx)
		a.tabletBarrelSettingsClicks(gtx)
		a.diagnosticClicks(gtx)
		a.toolbarSettingsClicks(gtx)
	}
	if s.close.Clicked(gtx) || s.dimmer.Clicked(gtx) {
		s.over = false
	}
	if s.dark.Clicked(gtx) && lightTheme || s.light.Clicked(gtx) && !lightTheme {
		a.toggleTheme()
	}
	if s.recent.Clicked(gtx) {
		a.sortNotes(false)
	}
	if s.byName.Clicked(gtx) {
		a.sortNotes(true)
	}
	if s.dott.Clicked(gtx) {
		a.cfg.NewFormat = "dott"
		keep()
	}
	if s.xopp.Clicked(gtx) {
		a.cfg.NewFormat = "xopp"
		keep()
	}
	for i := range s.saves {
		if s.saves[i].Clicked(gtx) {
			a.cfg.AutosaveSecs = autosaves[i]
			keep()
		}
	}
	for i := range s.accents {
		if s.accents[i].Clicked(gtx) {
			accentName = accents[i].name
			applyTheme(lightTheme, a.th)
			keep()
		}
	}
	for i := range s.sizes {
		if s.sizes[i].Clicked(gtx) {
			setUIScale(uiSizes[i])
			keep()
		}
		if s.cards[i].Clicked(gtx) {
			a.cfg.CardSize = i - 1
			keep()
		}
	}
	if s.startHome.Clicked(gtx) {
		a.cfg.OpenLast = false
		keep()
	}
	if s.startLast.Clicked(gtx) {
		a.cfg.OpenLast = true
		keep()
	}
	if s.eraseWhole.Clicked(gtx) {
		a.cv.EraserMode = canvas.EraseStroke
	}
	if s.erasePrecise.Clicked(gtx) {
		a.cv.EraserMode = canvas.ErasePartial
	}
	if s.penDot.Clicked(gtx) {
		a.cv.PenCrosshair = false
		keep()
	}
	if s.penCross.Clicked(gtx) {
		a.cv.PenCrosshair = true
		keep()
	}
	if s.livePenPreviewAvailable && s.livePenPreview.Update(gtx) {
		if setTabletLivePenPreview(s.livePenPreview.Value) {
			a.cfg.LivePenPreview = s.livePenPreview.Value
			for _, peer := range []*App{a.pane, a.pageNotesParent} {
				if peer != nil {
					peer.cfg.LivePenPreview = a.cfg.LivePenPreview
				}
			}
			keep()
		} else {
			s.livePenPreviewAvailable, s.livePenPreview.Value = false, false
			a.notify("Live pen preview is unavailable on this tablet")
		}
	} else {
		s.livePenPreview.Value = a.cfg.LivePenPreview
	}
	if s.keepButtons.Update(gtx) {
		a.cfg.KeepButtons = s.keepButtons.Value
		keep()
	} else {
		s.keepButtons.Value = a.cfg.KeepButtons
	}
	if s.backup.Clicked(gtx) {
		a.drainCloseDraft(gtx)
		a.backUp()
	}
	if tabletPrivateNoteEnabled && s.privateNote.Clicked(gtx) {
		if !openTabletPrivateNote() {
			a.notify("Private note requires Android 11 or later.")
		}
	}
	if s.verifyBackup.Clicked(gtx) {
		a.verifyBackup()
	}
	if s.clearRecent.Clicked(gtx) {
		a.cfg.Recent = nil
		keep()
		a.notify("Recent list cleared")
	}
	// A switch that's on means the setting isn't turned off.
	for _, b := range []struct {
		w   *widget.Bool
		off *bool
	}{{&s.motion, &motionOff}, {&s.hint, &a.cfg.NoFocusHint}, {&s.updates, &a.cfg.NoUpdateCheck},
		{&s.art, &a.cfg.NoPenArt}, {&s.labels, &a.cfg.NoFileLabels}, {&s.askTrash, &a.cfg.NoTrashAsk}} {
		if b.w.Update(gtx) {
			*b.off = !b.w.Value
			keep()
		} else {
			b.w.Value = !*b.off
		}
	}
	if now := a.penPrefs(); now != s.saved && !a.sensF.Dragging() && !a.smoothF.Dragging() {
		s.saved = now
		keep()
	}
	if s.folder.Clicked(gtx) {
		a.chooseSaveFolder()
	}
	if s.reveal.Clicked(gtx) {
		a.revealSaveFolder()
	}
	if s.page.Clicked(gtx) {
		a.cfg.DefaultPage = settings.PageTemplate{}
		keep()
		a.notify("New notebooks: back to A4 lined white")
	}
	if !tabletHomePenPreview && s.picture.Clicked(gtx) {
		a.chooseAvatar()
	}
	if s.keys.Clicked(gtx) {
		a.openShortcuts()
	}
	if s.tour.Clicked(gtx) {
		startTour := func(a *App) {
			a.leavePages()
			a.tourUI = tourState{on: true, home: true, steps: homeTourSteps()}
		}
		if !a.home {
			a.goHomeThen(startTour)
		} else {
			startTour(a)
		}
	}
	if s.check.Clicked(gtx) {
		if rel, ok := newerRelease(); ok {
			a.getUpdate(rel)
		} else {
			a.notify("Checking for updates…")
			a.checkUpdate(true)
		}
	}
	if s.github.Clicked(gtx) {
		openExternal(RepoURL)
	}
	if s.reset.Clicked(gtx) {
		if gtx.Now.Before(s.resetBy) {
			s.resetBy = time.Time{}
			a.resetSettings()
		} else {
			s.resetBy = gtx.Now.Add(4 * time.Second)
		}
	}
}

// resetSettings puts the preferences back as they came. The notebooks,
// where they're kept, saved pens, shortcuts and the local picture stay.
func (a *App) resetSettings() {
	old, d := a.cfg, settings.Default()
	d.SaveDir, d.Recent, d.RecentColors, d.PenFavs, d.Keys = old.SaveDir, old.Recent, old.RecentColors, old.PenFavs, old.Keys
	d.TourDone, d.HomeTourDone, d.TabletGuideSeen = old.TourDone, old.HomeTourDone, old.TabletGuideSeen
	d.SearchIntroDone, d.NotesSeen = old.SearchIntroDone, old.NotesSeen
	a.cfg = d
	a.setTabletSessionSummary(false)
	a.applySettings()
	a.matchInk(a.doc.Pages[0])
	a.homeUI.byName, motionOff = false, false
	a.homeUI.dateGroups.mode, a.homeUI.dateGroups.filter, a.homeUI.dateGroups.groups = "", "", nil
	accentName = ""
	setUIScale(0)
	applyTheme(false, a.th)
	settings.Save(a.collectSettings())
	a.settingsUI.saved = a.penPrefs()
	a.notify("Saved: settings are back to their defaults")
}

// sortNotes orders Home's notebooks by name or by when they changed.
func (a *App) sortNotes(byName bool) {
	a.homeUI.byName, a.cfg.SortByName = byName, byName
	if tabletHomePenPreview {
		a.homeUI.dateGroups.mode, a.homeUI.dateGroups.filter, a.homeUI.dateGroups.groups = "", "", nil
		a.homeUI.list.Position = layout.Position{}
		a.saveLibraryDateOrder("")
		return
	}
	settings.Save(a.collectSettings())
}

// setting is one row: what it is, a line about it, and its control.
type setting struct {
	name, about string
	control     layout.Widget
}

func (a *App) settingsView(gtx C) D {
	a.diagnosticSettingsReset()
	s := &a.settingsUI
	s.list.Axis = layout.Vertical
	if s.icons.palette == nil {
		s.icons.palette = iconGlyph(icons.ImagePalette)
		s.icons.folder = iconGlyph(iconsFolder)
		s.icons.save = iconGlyph(iconsSave)
		s.icons.bell = iconGlyph(icons.SocialNotifications)
		s.icons.camera = iconGlyph(icons.ImageCameraAlt)
	}
	on := func(b *widget.Bool, label string) layout.Widget {
		return func(gtx C) D { return a.onOff(gtx, b, label) }
	}
	pick := func(segs ...segment) layout.Widget { return func(gtx C) D { return segmented(gtx, a, segs) } }
	button := func(c *widget.Clickable, g glyph, label string) layout.Widget {
		return func(gtx C) D { return a.flatButton(gtx, c, g, label, false) }
	}
	slider := func(f *widget.Float, name, value string) layout.Widget {
		return func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					w := min(gtx.Dp(170), gtx.Constraints.Max.X/2)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					sl := material.Slider(a.th, f)
					sl.Color, sl.FingerSize = cAccent, 22
					d := recordWidget(gtx, sl.Layout)
					defer clip.Rect{Max: d.dims.Size}.Push(gtx.Ops).Pop()
					semantic.DescriptionOp(name).Add(gtx.Ops)
					d.call.Add(gtx.Ops)
					return d.dims
				}),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(64) // the values line up at the right
					l := material.Body2(a.th, value)
					l.Color, l.TextSize, l.Alignment = cMuted, unit.Sp(12.5), text.End
					return l.Layout(gtx)
				}),
			)
		}
	}
	xopp := a.cfg.NewFormat == "xopp"
	saves := make([]segment, 0, len(autosaves))
	for i, sec := range autosaves {
		label := fmt.Sprintf("%d s", sec)
		if sec == 60 {
			label = "1 min"
		}
		saves = append(saves, segment{&s.saves[i], label, a.autosaveEvery() == time.Duration(sec)*time.Second})
	}
	check, checkGlyph := "Check now", gExport
	if rel, ok := newerRelease(); ok {
		check, checkGlyph = updateLabel(rel, "Get "+rel.Version+updateSize(rel)), updateGlyph(rel)
	}
	reset := "Reset"
	if gtx.Now.Before(s.resetBy) {
		reset = "Click again to reset"
		gtx.Execute(op.InvalidateCmd{At: s.resetBy})
	}
	page := func(gtx C) D { return D{} }
	if a.cfg.DefaultPage.W != 0 {
		page = button(&s.page, gUndo, "Reset")
	}

	size := func(c *[3]widget.Clickable, now int) layout.Widget {
		return pick(segment{&c[0], "Small", now == 0}, segment{&c[1], "Normal", now == 1}, segment{&c[2], "Large", now == 2})
	}
	uiSize := max(0, slices.Index(uiSizes[:], uiScale))
	if len(s.accents) == 0 {
		s.accents = make([]widget.Clickable, len(accents))
	}
	colours := func(gtx C) D {
		ws := make([]layout.Widget, 0, len(accents))
		for i, c := range accents {
			col := c.c
			if c.name == "" { // the theme's own
				col = darkPalette.accent
				if lightTheme {
					col = lightPalette.accent
				}
			}
			ws = append(ws, func(gtx C) D { return a.swatch(gtx, &s.accents[i], col, c.name == accentName) })
		}
		return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return flow(gtx, ws...) }) // a swatch leaves room below
	}
	backup, recents := "Back up…", func(gtx C) D { return D{} }
	if s.backing {
		backup = "Backing up…"
	}
	verify := "Verify…"
	if s.verifyingBackup {
		verify = "Verifying…"
	}
	if len(a.cfg.Recent) > 0 {
		recents = button(&s.clearRecent, gClose, "Clear")
	}

	appearance := group{s.icons.palette, "Appearance", []setting{
		{"Theme", "", pick(segment{&s.dark, "Dark", !lightTheme}, segment{&s.light, "Light", lightTheme})},
		{"Accent colour", "For buttons and what's chosen.", colours},
		{"Interface size", "Your pages stay the size they are.", size(&s.sizes, uiSize)},
		{"Animations", "Smooth buttons, pages and notifications.", on(&s.motion, "Animations")},
		{"Background drawing", "The pen behind Home's pages.", on(&s.art, "Background drawing")},
	}}
	notebooks := group{gSetup, "Notebooks", []setting{
		{"Notebook folder", shortPath(a.cfg.Dir()), func(gtx C) D {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(button(&s.reveal, gWindow, "Show")),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(button(&s.folder, s.icons.folder, "Change…")))
		}},
		{"New notebooks are", ".dott keeps everything in one file; .xopp also opens in Xournal++.", pick(segment{&s.dott, ".dott", !xopp}, segment{&s.xopp, ".xopp", xopp})},
		{"First page", a.defaultSummary() + ". Change it in a notebook, in Page setup.", page},
		{"Save every", "An open notebook saves itself while you write.", pick(saves...)},
		{"Ask before the Trash", "When you delete a notebook.", on(&s.askTrash, "Ask before the Trash")},
	}}
	home := group{gHome, "Home", []setting{
		{"Start with", "When dot! opens.", pick(segment{&s.startHome, "Home", !a.cfg.OpenLast}, segment{&s.startLast, "Last notebook", a.cfg.OpenLast})},
		{"Notebook size", "", size(&s.cards, a.cfg.CardSize+1)},
		{"Sort by", "", pick(segment{&s.recent, "Recent", !a.homeUI.byName}, segment{&s.byName, "A–Z", a.homeUI.byName})},
		{"File type labels", "PDF and Xournal++, on the notebooks.", on(&s.labels, "File type labels")},
	}}
	if touchUI {
		home.rows[0].about = "Show Continue on Home, or reopen your last file."
		home.rows = append(home.rows, setting{"Previous session summary",
			"Show start, end and foreground notebook time on Continue. Stored only here.",
			on(&s.sessionSummary, "Previous session summary")})
	}
	data := group{s.icons.save, "Your data", []setting{
		{"Back up notebooks", s.library + "Saves the folder and PDF side notes in one verified ZIP.", button(&s.backup, gExport, backup)},
		{"Verify backup", "Checks ZIP files without restoring or changing anything.", button(&s.verifyBackup, gDone, verify)},
		{"Recent list", "In a notebook's menu. The notebooks stay.", recents},
	}}
	if tabletPrivateNoteAvailable() {
		data.rows = append(data.rows, setting{"Private note", "Device-locked local text note, separate from notebooks. Not backed up.", button(&s.privateNote, iconGlyph(icons.ActionLock), "Open")})
	}
	writing := group{gPen, "Writing", []setting{
		{"Pressure sensitivity", "How much pressing harder thickens the ink.", slider(&a.sensF, "Pressure sensitivity", sensLabel(a.cv.Ink.Sensitivity))},
		{"Stabiliser", "Steadies shaky lines.", slider(&a.smoothF, "Stabiliser", fmt.Sprintf("%.0f%%", a.cv.Ink.Smoothing*100))},
		{"Tapered ends", "Strokes start and finish thin.", on(&a.taperB, "Tapered ends")},
		{"Draw and hold for shapes", "Hold the pen still and a rough shape becomes a clean one.", on(&a.snapB, "Draw and hold for shapes")},
		{"Straight highlights", "The highlighter follows the line of words.", on(&a.hlSnapB, "Straight highlights")},
		{"Hand-drawn shapes", "New shapes look sketched.", on(&a.sketchB, "Hand-drawn shapes")},
		{"Eraser removes", "", pick(segment{&s.eraseWhole, "Whole strokes", a.cv.EraserMode == canvas.EraseStroke}, segment{&s.erasePrecise, "Only what it touches", a.cv.EraserMode == canvas.ErasePartial})},
		{"Pen pointer", "What the pen and highlighter show.", pick(segment{&s.penDot, "Dot", !a.cv.PenCrosshair}, segment{&s.penCross, "System cursor", a.cv.PenCrosshair})},
		{"Keep buttons in view", "Undo, pages and the rest don't hide in the corners.", on(&s.keepButtons, "Keep buttons in view")},
	}}
	notify := group{s.icons.bell, "Notifications", []setting{
		{"Focus mode reminder", "Shown when a notebook opens.", on(&s.hint, "Focus mode reminder")},
	}}
	you := group{gPerson, "Profile", []setting{
		{"Profile picture", "Stored only on this tablet.", button(&s.picture, s.icons.camera, "Change…")},
	}}
	about := group{gInfo, "About", []setting{
		{"dot! " + update.Version, "", button(&s.check, checkGlyph, check)},
		{"Check for updates daily", "Nothing is downloaded by itself.", on(&s.updates, "Check for updates daily")},
		{"Keyboard shortcuts", "See and change every key.", button(&s.keys, gKeyboard, "Open")},
		{"Tour of Home", "", button(&s.tour, gHelp, "Take it")},
		{"dot! on GitHub", "", button(&s.github, githubGlyph, "Open")},
		{"Reset settings", "Your notebooks, saved pens and shortcuts stay.", button(&s.reset, gUndo, reset)},
	}}

	toolbar := group{gSetup, "Toolbar layout", nil}
	stylus := group{gPen, "S Pen & stylus", nil}
	help := group{gHelp, "App & help", nil}
	diagnostics := group{gSetup, "Diagnostics", nil}
	if touchUI {
		// Move hardware/pressure controls without duplicating the same
		// widget in two groups, which would steal its pointer events.
		stylus.rows = append(stylus.rows, writing.rows[0])
		writing.rows = writing.rows[1:]
		stylus.rows = append(stylus.rows, setting{"PenDock", "Replace the main toolbar with an optional writing dock.", a.penDockControls})
		if s.livePenPreviewAvailable {
			stylus.rows = append(stylus.rows, setting{"Live pen preview (experimental)", "Tries to reduce visible pen lag. Saved ink never uses prediction.", on(&s.livePenPreview, "Live pen preview (experimental)")})
		}
		stylus.rows = a.penDockFollowRows(stylus.rows)
		stylus.rows = a.tabletBarrelSettingsRows(stylus.rows)
		help.rows = append(help.rows, about.rows[:4]...)
		help.rows = append(help.rows, about.rows[5], setting{"Feature guide", "Reading, writing and managing your files.", button(&a.featureGuide.settingsOpen, gHelp, "Open guide")})
		about.rows = []setting{
			{"dot for tablet", "Version " + update.Version, func(C) D { return D{} }},
			about.rows[4],
		}
		diagnostics.rows = a.diagnosticRows(nil)
		toolbar.rows = a.studyPlannerRows(a.toolbarRows())
	}
	// Wide tablet Settings uses a persistent navigation rail and lays out
	// only the selected group. Narrow panes still show one list.
	sections := []settingsSection{
		{"Writing & stylus", gPen, []group{stylus, writing}},
		{"Reading", gPDF, []group{toolbar}},
		{"Appearance", s.icons.palette, []group{appearance}},
		{"Library", gHome, []group{home}},
		{"Notebooks", gSetup, []group{notebooks}},
		{"Your data", s.icons.save, []group{data}},
		{"App & help", gHelp, []group{help}},
		{"About", gInfo, []group{about}},
	}
	if !tabletHomePenPreview {
		sections = slices.Insert(sections, 6, settingsSection{"Profile", gPerson, []group{you}})
	}
	if len(diagnostics.rows) > 0 {
		sections = append(sections, settingsSection{"Diagnostics", diagnostics.icon, []group{diagnostics}})
	}

	split := touchUI && gtx.Constraints.Max.X >= gtx.Dp(680) && gtx.Constraints.Max.X > gtx.Constraints.Max.Y
	if touchUI && s.split != split {
		s.list = widget.List{List: layout.List{Axis: layout.Vertical}}
		s.split = split
	}
	if split && s.jump {
		s.section = settingsSectionForRow(sections, s.find, s.section)
	}
	active := max(0, min(s.section, len(sections)-1))
	// The list requests one or more groups as one child. Without culling, a
	// swipe re-lays out every offscreen control, including all their labels.
	viewport := gtx.Constraints.Max.Y
	var from, to int
	var cull bool
	column := func(groups ...group) layout.Widget {
		return func(gtx C) D {
			ch := make([]layout.FlexChild, 0, len(groups))
			y := 0 // how far down the column each group starts
			for _, g := range groups {
				if touchUI {
					// Each group owns a fresh row slice and is used in just one column.
					g.rows = slices.DeleteFunc(g.rows, func(r setting) bool { return tabletSettingHidden(r.name) })
				}
				// A tablet can hide the last control in a section. Never keep
				// a dangling heading or measure an empty card for it.
				if len(g.rows) == 0 {
					continue
				}
				ch = append(ch, layout.Rigid(func(gtx C) D {
					if cull {
						sz := s.measure.groups[g.name]
						if sz.Y > 0 && (y+sz.Y < from || y > to) {
							y += sz.Y
							return D{Size: sz}
						}
					}
					d := a.settingsGroup(gtx, g, y, from, to)
					a.diagnosticSettingsGroup(g.name, y, d.Size.Y)
					if touchUI {
						s.measure.groups[g.name] = d.Size
					}
					y += d.Size.Y
					return d
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
		}
	}
	all := func(gtx C) (dims D) {
		w, gap := gtx.Constraints.Max.X, gtx.Dp(24)
		if touchUI {
			key := settingsMeasureKey{width: w, section: active, metric: gtx.Metric,
				check: check, backup: backup, verify: verify, library: s.library, reset: reset,
				page: a.cfg.DefaultPage, toolbarRows: len(toolbar.rows), stylusRows: len(stylus.rows), recent: len(a.cfg.Recent) > 0, penDock: a.cfg.PenDock, hardwareHints: hardwareShortcutUI()}
			if s.measure.groups == nil || s.measure.key != key {
				s.measure = settingsMeasure{key: key, groups: make(map[string]image.Point, 9), rows: make(map[settingsRowID]int, 40)}
			}
			defer func() { s.measure.height = dims.Size.Y }()
			// Gio updates Position before asking for this child and clamps
			// overscroll afterwards. Keep the end and the old title in view
			// during that adjustment, and measure all rows on a palette jump.
			pos := s.list.Position
			body := 1
			if split || s.over && !a.home {
				body = 0
			}
			cull = !s.jump && s.measure.height > 0 && pos.First <= body
			pad := gtx.Dp(32)
			from = max(0, min(pos.Offset, s.measure.height-viewport)-pad)
			if pos.First < body {
				from = 0
			}
			to = max(0, pos.Offset) + viewport + pad
			if !cull {
				from, to = 0, 0
			}
		}
		if split {
			return column(sections[active].groups...)(gtx)
		}
		if w < gtx.Dp(860) {
			return column(appearance, home, notebooks, writing, stylus, toolbar, notify, data, you, help, about, diagnostics)(gtx)
		}
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, (w-gap)/2
		left := column(appearance, home, notebooks, toolbar, you)(gtx)
		defer offset(gtx, (w+gap)/2, 0).Pop()
		right := column(writing, stylus, notify, data, help, about, diagnostics)(gtx)
		return D{Size: image.Pt(w, max(left.Size.Y, right.Size.Y))}
	}
	if s.jump { // after this frame has measured where the row is
		first := 1 // under the title
		if split || s.over && !a.home {
			first = 0
		}
		defer func() {
			s.jump = false
			s.list.Position = layout.Position{First: first, Offset: max(0, s.findY-gtx.Dp(60))}
			gtx.Execute(op.InvalidateCmd{})
		}()
	}
	if split {
		return a.splitSettings(gtx, sections, all)
	}
	if s.over && !a.home { // the title stays, with the ✕
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: pagePad(gtx), Right: 16}.Layout(gtx, func(gtx C) D {
					return a.pageTitle(gtx, "Settings", "Changes are saved as you make them", func(gtx C) D {
						return a.iconBtnFeedback(gtx, &s.close, gClose, false, "Close settings", !touchUI)
					})
				})
			}),
			layout.Flexed(1, func(gtx C) D { return a.pageList(gtx, &s.list, []layout.Widget{all}) }),
		)
	}
	return a.pageList(gtx, &s.list, []layout.Widget{
		func(gtx C) D { return a.pageTitle(gtx, "Settings", "Changes are saved as you make them", nil) },
		all,
	})
}

// group is some settings under a heading.
type group struct {
	icon glyph
	name string
	rows []setting
}

// top is how far down its column the group starts, to find a row by.
func (a *App) settingsGroup(gtx C, g group, top, from, to int) D {
	w := gtx.Constraints.Max.X
	ss := &a.settingsUI
	glow := ss.find != "" && gtx.Now.Before(ss.findAt.Add(findGlow))
	if glow {
		gtx.Execute(op.InvalidateCmd{At: ss.findAt.Add(findGlow)})
	}
	y := top // the rows' top, once the heading is laid out
	ch := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		d := layout.Inset{Left: 2, Bottom: 10}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(16)
					g.icon(gtx, sz, cAccent)
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(func(gtx C) D {
					l := material.Body2(a.th, g.name)
					l.Color, l.TextSize, l.Font.Weight = cText, unit.Sp(14), font.SemiBold
					return l.Layout(gtx)
				}),
			)
		})
		y += d.Size.Y
		return d
	})}
	ch = append(ch, layout.Rigid(func(gtx C) D {
		m := recordWidget(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = w
			// A partially visible group can contain more than a screen of
			// hidden controls. Reuse only row heights (not painted operations
			// or event handlers) under the same measurement key. With no
			// previous measure or on a palette jump, to==0 measures all.
			ry, inset, line := 0, gtx.Dp(16), max(1, gtx.Dp(1))
			for i, r := range g.rows {
				if i > 0 {
					if to == 0 || (y+ry+line >= from && y+ry <= to) {
						paint.FillShape(gtx.Ops, cardLine, clip.Rect(image.Rect(inset, ry, w-inset, ry+line)).Op())
					}
					ry += line
				}
				found := r.name == ss.find
				if found {
					ss.findY = y + ry
				}
				id := settingsRowID{g.name, r.name}
				if h := ss.measure.rows[id]; to > 0 && h > 0 && (y+ry+h < from || y+ry > to) {
					ry += h
					continue
				}
				off := offset(gtx, 0, ry)
				var d D
				tag := settingsHoverTag{row: id}
				hit := touchUI && (to == 0 || y+ry <= to)
				hover := hit && ss.hover.over(gtx, tag)
				if found && glow || hover {
					row := recordWidget(gtx, func(gtx C) D { return a.settingRow(gtx, r, w) })
					if found && glow {
						rr := image.Rect(gtx.Dp(4), gtx.Dp(3), w-gtx.Dp(4), row.dims.Size.Y-gtx.Dp(3))
						paint.FillShape(gtx.Ops, withAlpha(cAccent, 0x2c), clip.UniformRRect(rr, gtx.Dp(9)).Op(gtx.Ops))
					} else {
						paintSettingsHover(gtx, row.dims.Size)
					}
					row.call.Add(gtx.Ops)
					d = row.dims
				} else {
					d = a.settingRow(gtx, r, w)
				}
				if hit && (to == 0 || y+ry+d.Size.Y >= from) {
					settingsHoverArea(gtx, tag, d.Size)
				}
				off.Pop()
				if touchUI {
					ss.measure.rows[id] = d.Size.Y
				}
				ry += d.Size.Y
			}
			return D{Size: image.Pt(w, ry)}
		})
		r := image.Rectangle{Max: image.Pt(w, m.dims.Size.Y)}
		rad := gtx.Dp(12)
		if touchUI {
			settingsCard(gtx, r, rad, cardBG, cardLine)
		} else {
			paint.FillShape(gtx.Ops, cardBG, clip.UniformRRect(r, rad).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, cardLine, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
		}
		m.call.Add(gtx.Ops)
		return D{Size: r.Max}
	}))
	return layout.Inset{Bottom: 24}.Layout(gtx, func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...) })
}

// settingRow: the words on the left, the control on the right (or under
// them, if there isn't room for both).
func (a *App) settingRow(gtx C, s setting, w int) D {
	pad := gtx.Dp(16)
	words := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				l := material.Body2(a.th, s.name)
				l.Color, l.TextSize, l.Font.Weight = cText, unit.Sp(13.5), font.Medium
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				if s.about == "" {
					return D{}
				}
				return layout.Inset{Top: 1}.Layout(gtx, func(gtx C) D { return a.text(gtx, s.about, cMuted, 12) })
			}),
		)
	}
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(w-2*pad, gtx.Constraints.Max.Y)}
	ctl := recordWidget(free, s.control)
	wg := free
	beside := w - 2*pad - ctl.dims.Size.X - gtx.Dp(16)
	stacked := beside < gtx.Dp(150)
	if !stacked {
		wg.Constraints.Max.X = beside
	}
	txt := recordWidget(wg, words)
	vpad := gtx.Dp(11)
	t := offset(gtx, pad, vpad)
	defer t.Pop()
	if stacked {
		txt.call.Add(gtx.Ops)
		defer offset(gtx, 0, txt.dims.Size.Y+gtx.Dp(8)).Pop()
		ctl.call.Add(gtx.Ops)
		return D{Size: image.Pt(w, 2*vpad+txt.dims.Size.Y+gtx.Dp(8)+ctl.dims.Size.Y)}
	}
	h := max(txt.dims.Size.Y, ctl.dims.Size.Y, gtx.Dp(34)) // every row as tall
	o := offset(gtx, 0, (h-txt.dims.Size.Y)/2)
	txt.call.Add(gtx.Ops)
	o.Pop()
	o = offset(gtx, w-2*pad-ctl.dims.Size.X, (h-ctl.dims.Size.Y)/2)
	ctl.call.Add(gtx.Ops)
	o.Pop()
	return D{Size: image.Pt(w, h+2*vpad)}
}

// ---- shared by the pages beside the sidebar ----

// leavePages goes back to the notebooks from any other page of Home.
func (a *App) leavePages() {
	a.settingsUI.on, a.homeUI.gallery = false, false
}

// homePage is which page of Home is showing.
func (a *App) homePage() string {
	switch {
	case a.settingsUI.on:
		return "settings"
	case a.homeUI.gallery:
		return "templates"
	}
	return "notebooks"
}

// pagePad is the space at a page's sides.
func pagePad(gtx C) unit.Dp {
	if gtx.Constraints.Max.X < gtx.Dp(640) {
		return 16
	}
	return 28
}

// scroll is a page's list, with a slim scrollbar over its edge.
func (a *App) scroll(l *widget.List) material.ListStyle {
	if touchUI && (l == &a.settingsUI.list || l == &a.homeUI.list) {
		l.SetDirectDrag(true)
	}
	s := material.List(a.th, l)
	s.AnchorStrategy = material.Overlay
	s.Indicator.Color, s.Indicator.HoverColor = withAlpha(cText, 0x30), withAlpha(cText, 0x70)
	s.Indicator.MinorWidth, s.Indicator.CornerRadius = 5, 2.5
	return s
}

// pageList scrolls parts down a page.
func (a *App) pageList(gtx C, l *widget.List, parts []layout.Widget) D {
	pad := pagePad(gtx)
	before := l.Position
	d := a.scroll(l).Layout(gtx, len(parts)+1, func(gtx C, i int) D {
		if i == len(parts) {
			return D{Size: image.Pt(0, gtx.Dp(24))}
		}
		return layout.Inset{Left: pad, Right: pad}.Layout(gtx, parts[i])
	})
	// The fling requests its own display ticks. Keep the next one queued
	// during direct dragging too, only after actual displacement. A still
	// finger, tap or clamped edge does not run a redraw loop.
	if touchUI && l == &a.settingsUI.list && l.List.Dragging() &&
		(before.First != l.Position.First || before.Offset != l.Position.Offset) {
		gtx.Execute(op.InvalidateCmd{})
	}
	return d
}

// pageTitle heads a page: its name, a quiet line, and (right may be nil)
// what it can do, on the right or below.
func (a *App) pageTitle(gtx C, name, sub string, right layout.Widget) D {
	return layout.Inset{Top: 16, Bottom: 14}.Layout(gtx, func(gtx C) D {
		words := func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					l := material.Body1(a.th, name)
					l.Font.Weight, l.Color, l.TextSize, l.MaxLines = font.SemiBold, cText, unit.Sp(20), 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx C) D {
					if sub == "" {
						return D{}
					}
					return a.text(gtx, sub, cMuted, 12.5)
				}),
			)
		}
		if right == nil {
			return words(gtx)
		}
		if fitsInRow(gtx, gtx.Dp(16), words, right) {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, words), layout.Rigid(right))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(words),
			layout.Rigid(func(gtx C) D { return layout.Inset{Top: 10}.Layout(gtx, right) }),
		)
	})
}

// groupTitle is a quiet heading over a group of things.
func (a *App) groupTitle(gtx C, s string) D {
	return layout.Inset{Top: 4, Bottom: 10}.Layout(gtx, func(gtx C) D {
		l := material.Body2(a.th, s)
		l.Color, l.TextSize, l.Font.Weight = cMuted, unit.Sp(12.5), font.SemiBold
		return l.Layout(gtx)
	})
}

func (a *App) saveLibraryDateOrder(mode string) {
	a.cfg.LibraryDateOrder = libraryDateMode(mode)
	settings.Save(a.collectSettings())
}
