package ui

func (a *App) penTextButton(gtx C) D {
	if a.penTextBtn.Clicked(gtx) {
		cv, owner := a.cv, a.doc
		insert := cv.PenTextTarget()
		if !openPenText(lightTheme, func(value string) {
			if value == "" {
				return
			}
			a.async(func() func() {
				return func() {
					if a.home || a.cv != cv || a.doc != owner || !insert(value) {
						a.notify("Couldn't insert text: the original page is no longer active")
						return
					}
					a.showStyle = false
				}
			})
		}) {
			a.notify("Couldn't open Pen to Text")
		}
	}
	return a.chip(gtx, &a.penTextBtn, "Pen to Text", false)
}
