package ui

// A close click can arrive in the same frame as the last IME edit. The
// header handles clicks before the canvas normally drains editor events.
func (a *App) drainCloseDraft(gtx C) {
	if a.cv.Editing() {
		for {
			if _, ok := a.cv.Editor().Update(gtx); !ok {
				break
			}
		}
	}
	if a.pdfSticky.show {
		for {
			if _, ok := a.pdfSticky.editor.Update(gtx); !ok {
				break
			}
		}
	}
}

// Finalize both kinds of editors before checking Dirty. A keystroke may not
// yet have changed the document, and a background save may hold an older
// snapshot; reserving a new synchronous write orders it after those saves.
func (a *App) saveNotebookForClose() bool {
	a.cv.FinishText()
	a.finishPDFSticky(false)
	if !a.doc.Dirty && len(a.saving) == 0 {
		return true
	}
	path := a.path
	if path == "" {
		// The first background save may already own this untitled path.
		for candidate := range a.saving {
			path = candidate
			break
		}
		if path == "" {
			path = a.savePath()
		}
	}
	err := reserveNotebookSave(path)(a.doc)
	a.saved(path, err, "")
	return err == nil
}

func (a *App) saveTabForClose() bool {
	return a.saveNotebookForClose() && a.rememberPDF(nil)
}

func (a *App) saveWindowForClose() bool {
	if !a.saveTabForClose() {
		if a.pane != nil && a.paneActive {
			a.pane.notify(a.toast)
		}
		return false
	}
	p := a.pane
	if p != nil && !p.saveTabForClose() {
		a.notify(p.toast)
		return false
	}
	return true
}
