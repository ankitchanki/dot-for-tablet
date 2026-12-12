package document

import (
	"encoding/json"
	"math"
	"strings"

	"gioui.org/f32"
)

// StudyAnchor is a zero-based page and an optional page-space passage. An
// existing page ID wins over its index when a notebook has been rearranged.
type StudyAnchor struct {
	Page   int        `json:"page"`
	PageID string     `json:"id,omitempty"`
	Box    [4]float32 `json:"box,omitempty"`
}

func (s StudyAnchor) Region() (Rect, bool) {
	for _, n := range s.Box {
		if math.IsNaN(float64(n)) || math.IsInf(float64(n), 0) {
			return Rect{}, false
		}
	}
	b := Rect{Min: f32.Pt(s.Box[0], s.Box[1]), Max: f32.Pt(s.Box[2], s.Box[3])}
	return b, b.Max.X > b.Min.X && b.Max.Y > b.Min.Y
}

func (s StudyAnchor) Index(pages []*Page) int {
	if s.PageID != "" {
		for i, p := range pages {
			if p.ID == s.PageID {
				return i
			}
		}
		return -1
	}
	if s.Page < 0 || s.Page >= len(pages) {
		return -1
	}
	return s.Page
}

// StudyLink points to a local library entry, named relative to the library
// root. It is never passed to a web/file URL handler. Backlinks go to source
// passages and use the same representation.
type StudyLink struct {
	Path    string      `json:"path"`
	Anchor  StudyAnchor `json:"anchor"`
	Caption string      `json:"caption,omitempty"`
}

const StudyLinkName = "inkstudylink"
const studyLinkAttr = "inkStudyLink"

func NewStudyLink(at f32.Point, box Rect, dst StudyLink) *RawElement {
	e := &RawElement{Name: StudyLinkName}
	e.SetAttr("x", num(at.X))
	e.SetAttr("y", num(at.Y))
	if box.Max.X > box.Min.X && box.Max.Y > box.Min.Y {
		e.SetAttr("w", num(box.Max.X-box.Min.X))
		e.SetAttr("h", num(box.Max.Y-box.Min.Y))
	}
	SetStudyLink(e, dst)
	return e
}

func SetStudyLink(e *RawElement, dst StudyLink) {
	if data, err := json.Marshal(dst); err == nil && len(data) <= 8192 {
		e.SetAttr(studyLinkAttr, string(data))
	}
}

func StudyLinkOf(e *RawElement) (link StudyLink, ok bool) {
	s := e.Attr(studyLinkAttr)
	if (e.Name != StudyLinkName && e.Name != "text") || len(s) == 0 || len(s) > 8192 ||
		json.Unmarshal([]byte(s), &link) != nil || strings.TrimSpace(link.Path) == "" || link.Anchor.Page < 0 {
		return StudyLink{}, false
	}
	return link, true
}

func StudyLinkPosition(e *RawElement) (p f32.Point, w, h float32) {
	p = f32.Pt(e.Float("x"), e.Float("y"))
	w, h = e.Float("w"), e.Float("h")
	if e.Name == "text" {
		p.X -= 13 // backlink beside the excerpt, not over the editable text
		w, h = 0, 0
	}
	for _, n := range []float32{p.X, p.Y, w, h} {
		if math.IsNaN(float64(n)) || math.IsInf(float64(n), 0) {
			return f32.Point{}, 0, 0
		}
	}
	return
}
