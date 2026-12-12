package ui

// menuBusy: something is up that must be dealt with first.
func (a *App) menuBusy() bool {
	h := &a.homeUI
	return h.saving || a.loading != "" || a.tourUI.on || a.exportUI.on && !a.home || a.linkUI.on || a.recall.mode != recallOff || a.keysUI.recording != "" ||
		a.home && (h.confirmDelete != nil || h.tagEdit.path != "")
}
