package ui

import (
	"strconv"

	"dot/internal/pdf"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type outlinePanel struct {
	path                           string
	active, loading, ready, failed bool
	loadButton                     widget.Clickable
	list                           widget.List
	rows                           []widget.Clickable
	entries                        []pdf.OutlineEntry
	// A unique token prevents stale work from being applied on A→B→A.
	request *byte
}

func (a *App) outlineSource() string {
	if !touchUI || a.cv == nil || a.doc == nil || len(a.doc.Pages) == 0 {
		return ""
	}
	if bg := a.doc.Pages[a.cv.Current()].Background; bg.Type == "pdf" {
		return bg.PDFPath
	}
	return ""
}

func (a *App) syncOutlineSource(path string) {
	if a.pdfOutline.path != path {
		a.pdfOutline = outlinePanel{path: path}
	}
}

// The source page and notebook page need not match after inserting, moving,
// duplicating or removing pages. Resolve against the live notebook on tap.
func (a *App) outlineJump(path string, page int) bool {
	for i, p := range a.doc.Pages {
		bg := p.Background
		if bg.Type == "pdf" && bg.PDFPath == path && bg.PDFPage == page {
			a.cv.ScrollToPage(i)
			return true
		}
	}
	return false
}

func (a *App) requestOutline(path string) {
	o := &a.pdfOutline
	if path == "" || o.path != path || o.loading {
		return
	}
	if o.ready {
		o.active = len(o.entries) > 0 && !o.active
		return
	}
	o.loading = true
	token, doc := new(byte), a.doc
	o.request = token
	a.async(func() func() {
		entries, err := pdf.ReadOutline(path)
		return func() {
			o := &a.pdfOutline
			if a.doc != doc || o.request != token || o.path != path {
				return
			}
			o.request, o.loading, o.ready, o.failed = nil, false, true, err != nil
			o.entries, o.active = entries, len(entries) > 0
			o.rows = make([]widget.Clickable, len(entries))
			o.list = widget.List{List: layout.List{Axis: layout.Vertical}}
		}
	})
}

func (a *App) outlineHeader(gtx C, path string) D {
	if path == "" {
		return D{}
	}
	o := &a.pdfOutline
	if o.loadButton.Clicked(gtx) {
		a.requestOutline(path)
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Inset{Left: 14, Right: 8, Bottom: 4}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = 0
		switch {
		case o.loading:
			return a.text(gtx, "Loading outline…", cMuted, 12)
		case o.failed:
			return a.text(gtx, "Outline unavailable", cMuted, 12)
		case o.ready && len(o.entries) == 0:
			return a.text(gtx, "No embedded outline", cMuted, 12)
		case o.active:
			return a.chip(gtx, &o.loadButton, "Show pages", true)
		default:
			return a.chip(gtx, &o.loadButton, "PDF outline", false)
		}
	})
}

func (a *App) outlineRow(gtx C, i int) D {
	o := &a.pdfOutline
	entry, button := o.entries[i], &o.rows[i]
	if button.Clicked(gtx) {
		if !a.outlineJump(o.path, entry.Page) {
			a.notify("That PDF page isn't in this notebook")
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	return button.Layout(gtx, func(gtx C) D {
		semantic.Button.Add(gtx.Ops)
		semantic.DescriptionOp(entry.Title).Add(gtx.Ops)
		return layout.Inset{Left: 12 + unit.Dp(min(4, entry.Depth)*8), Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					t := material.Body2(a.th, entry.Title)
					t.Color, t.MaxLines = cText, 2
					return t.Layout(gtx)
				}),
				layout.Rigid(func(gtx C) D {
					return a.text(gtx, "PDF page "+strconv.Itoa(entry.Page+1), cMuted, 11)
				}),
			)
		})
	})
}
