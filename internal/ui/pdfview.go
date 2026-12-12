package ui

import (
	"time"

	"gioui.org/op"

	"dot/internal/marks"
)

// Reading metadata is kept outside the notebook. It must not mark ink as
// edited, change Recents order or trigger thumbnail/PDF archive creation.
type pdfReading struct {
	saved, writing marks.PDFView
	done           chan error
}

func (a *App) flushPDFViews() {
	a.rememberPDF(nil)
	if a.pane != nil {
		a.pane.rememberPDF(nil)
	}
}

// During normal rendering: at most one off-thread write per settled view,
// and never wait for the filesystem. On Home/switch/detach, flush in order
// before the notebook can be reopened or renamed.
func (a *App) rememberPDF(gtx *C) bool {
	if !touchUI || a.home || a.cv == nil || a.path == "" {
		return true
	}
	view, ok, moving := a.cv.PDFView()
	if !ok || gtx != nil && moving {
		return true
	}
	r := &a.reading
	if r.done != nil {
		var err error
		if gtx == nil {
			err = <-r.done
		} else {
			select {
			case err = <-r.done:
			default:
				if view != r.writing {
					gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(100 * time.Millisecond)})
				}
				return true
			}
		}
		r.done = nil
		if err != nil {
			a.notify("Couldn't remember the PDF view")
			if gtx != nil {
				return true
			}
		} else {
			r.saved = r.writing
		}
	}
	if view == r.saved {
		return true
	}
	if gtx == nil {
		if err := marks.SetPDFView(a.path, view); err != nil {
			a.notify("Couldn't remember the PDF view: " + err.Error())
			return false
		} else {
			r.saved = view
		}
		return true
	}
	path, done := a.path, make(chan error, 1)
	r.writing, r.done = view, done
	go func() { done <- marks.SetPDFView(path, view) }()
	return true
}
