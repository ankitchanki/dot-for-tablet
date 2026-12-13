package ui

import (
	"image"
	"math"
	"strconv"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/document"
	"dot/internal/pdf"
)

type pdfHighlightIndex struct {
	source                    string
	doc                       *document.Document
	edits                     uint64
	active, busy, ready, more bool
	favorites                 bool
	switcher, filter          widget.Clickable
	list                      widget.List
	rows                      []pdfHighlightRow
	visible                   []int
	token                     *byte
}

type pdfHighlightRow struct {
	page       *document.Page
	layer      *document.Layer
	stroke     *document.Stroke
	pdfPage    int
	location   [4]float32
	excerpt    string
	jump, star widget.Clickable
}

type pdfHighlightQuery struct {
	page  int
	area  pdf.Box
	valid bool
}

func pdfHighlightRegion(p *document.Page, stroke *document.Stroke) (local [4]float32, query pdfHighlightQuery) {
	if len(stroke.Points) == 0 || p.Width <= 0 || p.Height <= 0 {
		return
	}
	box, ok := document.ItemBounds(stroke)
	if !ok {
		return
	}
	for _, n := range [4]float32{box.Min.X, box.Min.Y, box.Max.X, box.Max.Y} {
		if math.IsNaN(float64(n)) || math.IsInf(float64(n), 0) {
			return local, query
		}
	}
	bound := func(n, limit float32) float32 { return min(limit, max(n, 0)) }
	local = [4]float32{bound(box.Min.X, p.Width), bound(box.Min.Y, p.Height), bound(box.Max.X, p.Width), bound(box.Max.Y, p.Height)}
	// Infer a text candidate only from a level, line-shaped mark. A tall
	// freehand stroke, dot or circle stays a location-only page mark.
	x0, x1, y0, y1 := stroke.Points[0].X, stroke.Points[0].X, stroke.Points[0].Y, stroke.Points[0].Y
	for _, pt := range stroke.Points[1:] {
		x0, x1, y0, y1 = min(x0, pt.X), max(x1, pt.X), min(y0, pt.Y), max(y1, pt.Y)
	}
	thick := max(1, stroke.Width)
	if len(stroke.Points) < 2 || x1-x0 < 2*thick || y1-y0 > max(2, thick*.55) {
		return local, query
	}
	query = pdfHighlightQuery{page: p.Background.PDFPage, valid: true, area: pdf.Box{
		local[0] / p.Width, local[1] / p.Height, local[2] / p.Width, local[3] / p.Height,
	}}
	return
}

func (a *App) requestPDFHighlights(source string) {
	s := &a.pdfHighlights
	if source == "" || s.busy || s.ready && s.edits == a.doc.Edits {
		return
	}
	s.busy, s.ready, s.more = true, false, false
	doc, edits, token := a.doc, a.doc.Edits, new(byte)
	s.edits, s.token = edits, token
	s.rows = nil
	var queries []pdfHighlightQuery
	hasTextQuery := false
	const maxRows = 400
	for _, p := range doc.Pages {
		if b := p.Background; b.Type != "pdf" || b.PDFPath != source {
			continue
		}
		for _, l := range p.Layers {
			if l.Hidden {
				continue
			}
			for _, it := range l.Items {
				st, ok := it.(*document.Stroke)
				if !ok || st.Tool != document.ToolHighlighter {
					continue
				}
				if len(s.rows) == maxRows {
					s.more = true
					break
				}
				loc, q := pdfHighlightRegion(p, st)
				s.rows = append(s.rows, pdfHighlightRow{page: p, layer: l, stroke: st, pdfPage: p.Background.PDFPage, location: loc})
				queries = append(queries, q)
				hasTextQuery = hasTextQuery || q.valid
			}
			if s.more {
				break
			}
		}
		if s.more {
			break
		}
	}
	s.filterRows()
	if !hasTextQuery {
		s.busy, s.ready = false, true
		return
	}
	a.async(func() func() {
		results := make([]string, len(queries))
		for i, q := range queries {
			if q.valid {
				results[i], _ = pdf.HighlightLineAt(source, q.page, q.area)
			}
		}
		return func() {
			s := &a.pdfHighlights
			if s.token != token || a.doc != doc || s.source != source {
				return
			}
			s.busy, s.ready = false, true
			if s.edits != a.doc.Edits {
				s.ready = false
				return
			}
			for i := range results {
				s.rows[i].excerpt = results[i]
			}
		}
	})
}

func liveHighlightRow(d *document.Document, source string, r *pdfHighlightRow) int {
	for i, p := range d.Pages {
		if p != r.page || p.Background.Type != "pdf" || p.Background.PDFPath != source || p.Background.PDFPage != r.pdfPage {
			continue
		}
		for _, l := range p.Layers {
			if l != r.layer || l.Hidden {
				continue
			}
			for _, it := range l.Items {
				if it == r.stroke {
					return i
				}
			}
		}
	}
	return -1
}

func (a *App) jumpPDFHighlight(r *pdfHighlightRow) bool {
	i := liveHighlightRow(a.doc, a.pdfHighlights.source, r)
	if i < 0 {
		return false
	}
	return a.cv.ScrollToStudyAnchor(document.StudyAnchor{Page: i, PageID: r.page.ID, Box: r.location})
}

func (a *App) starPDFHighlight(r *pdfHighlightRow) bool {
	if liveHighlightRow(a.doc, a.pdfHighlights.source, r) < 0 {
		return false
	}
	orig := r.layer.Items
	next := append([]document.Item(nil), orig...)
	for i, it := range next {
		if it == r.stroke {
			clone := *r.stroke
			clone.Favorite = !clone.Favorite
			next[i] = &clone
			fresh := a.pdfHighlights.edits == a.doc.Edits
			a.hist.Do(a.doc, &document.SetItems{Page: r.page, Layer: r.layer, Old: orig, New: next})
			r.stroke = &clone
			if fresh {
				a.pdfHighlights.edits = a.doc.Edits
			}
			a.pdfHighlights.filterRows()
			return true
		}
	}
	return false
}

func (a *App) pdfHighlightHeader(gtx C, source string) D {
	if !touchUI || source == "" || a.chapters.on || a.pdfOutline.active {
		a.pdfHighlights.active = false
		return D{}
	}
	s := &a.pdfHighlights
	if s.source != source || s.doc != a.doc {
		*s = pdfHighlightIndex{source: source, doc: a.doc}
	}
	if s.switcher.Clicked(gtx) {
		s.active = !s.active
		s.list.Position = layout.Position{}
	}
	if s.active {
		a.requestPDFHighlights(source)
	}
	return layout.Inset{Left: 14, Right: 8, Bottom: 4}.Layout(gtx, func(g C) D {
		g.Constraints.Min.X = 0
		label := "Highlighted text"
		if s.active {
			label = "Show pages"
		}
		return a.chip(g, &s.switcher, label, s.active)
	})
}

func (s *pdfHighlightIndex) filterRows() {
	ids := make([]int, 0, len(s.rows))
	for i := range s.rows {
		if !s.favorites || s.rows[i].stroke.Favorite {
			ids = append(ids, i)
		}
	}
	s.visible = ids
}

func (a *App) pdfHighlightList(gtx C) D {
	s := &a.pdfHighlights
	if s.filter.Clicked(gtx) {
		s.favorites = !s.favorites
		s.filterRows()
		s.list.Position = layout.Position{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(g C) D {
			return layout.Inset{Left: 12, Right: 6, Bottom: 4}.Layout(g, func(g C) D {
				return a.chip(g, &s.filter, "Starred only", s.favorites)
			})
		}),
		layout.Rigid(func(g C) D {
			status := ""
			if s.busy {
				status = "Reading PDF text…"
			} else if s.more {
				status = "Showing first 400 marks"
			}
			if status == "" {
				return D{}
			}
			return layout.Inset{Left: 12, Right: 6, Bottom: 4}.Layout(g, func(g C) D { return a.text(g, status, cMuted, 11) })
		}),
		layout.Flexed(1, func(g C) D {
			ids := s.visible
			if len(ids) == 0 && !s.busy {
				hint := "Highlight a line in this PDF"
				if s.favorites {
					hint = "No starred lines yet"
				}
				return layout.Inset{Left: 12, Top: 4, Right: 6}.Layout(g, func(g C) D { return a.text(g, hint, cMuted, 12) })
			}
			s.list.Axis = layout.Vertical
			return material.List(a.th, &s.list).Layout(g, len(ids), func(g C, i int) D { return a.pdfHighlightRow(g, &s.rows[ids[i]]) })
		}),
	)
}

func (a *App) pdfHighlightRow(gtx C, r *pdfHighlightRow) D {
	var tapped bool
	if r.star.Clicked(gtx) {
		tapped = a.starPDFHighlight(r)
	}
	if r.jump.Clicked(gtx) {
		tapped = a.jumpPDFHighlight(r) || tapped
		if tapped {
			a.showPages = false
		}
	}
	if tapped {
		gtx.Execute(op.InvalidateCmd{})
	}
	color := gStar
	label := "Star highlight"
	if r.stroke.Favorite {
		color = iconGlyph(icons.ToggleStar)
		label = "Unstar highlight"
	}
	excerpt := r.excerpt
	if excerpt == "" {
		excerpt = "Page mark"
	}
	return layout.Inset{Left: 9, Right: 7, Bottom: 5}.Layout(gtx, func(g C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(g,
			layout.Flexed(1, func(g C) D {
				return r.jump.Layout(g, func(g C) D {
					semantic.Button.Add(g.Ops)
					semantic.DescriptionOp(excerpt).Add(g.Ops)
					text := material.Body2(a.th, excerpt)
					text.MaxLines, text.Color = 3, cText
					return layout.Inset{Top: 5, Bottom: 4}.Layout(g, func(g C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(g,
							layout.Rigid(text.Layout),
							layout.Rigid(func(g C) D { return a.text(g, "PDF page "+strconv.Itoa(r.pdfPage+1), cMuted, 11) }))
					})
				})
			}),
			layout.Rigid(func(g C) D {
				g.Constraints.Min = image.Point{}
				return a.iconBtnFeedback(g, &r.star, color, r.stroke.Favorite, label, false)
			}),
		)
	})
}
