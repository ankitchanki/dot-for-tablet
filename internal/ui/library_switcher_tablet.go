//go:build android || tabletpreview

package ui

func (a *App) openLibrarySibling(path string) {
	if a.homeUI.saving || a.loading != "" || a.pageNotesParent != nil || !a.closePageNotes() {
		return
	}
	a.finishPDFSticky(true)
	a.cv.FinishText()
	open := func() { a.openAsync(path, nil) }
	if a.path == "" && isEmpty(a.doc) {
		open() // do not invent a notebook for an untouched blank sheet
		return
	}
	a.switchToImport(open)
}
