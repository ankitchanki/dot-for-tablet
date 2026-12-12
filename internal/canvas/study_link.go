package canvas

import (
	"dot/internal/marks"
	"image"
	"sort"
	"time"

	"dot/internal/document"
	"gioui.org/f32"
)

type StudyMark struct {
	Page   *document.Page
	Layer  *document.Layer
	Item   *document.RawElement
	Target document.StudyLink
	Point  f32.Point
	Width  float32
	Height float32
}

type studyMarkCache struct {
	seen, version uint64
	marks         []StudyMark
}

// Only visit visible marks, with a versioned cache so scrolling past a
// long page of handwritten notes does not repeatedly walk the ink.
func (c *Canvas) VisitStudyMarks(visit func(StudyMark)) {
	if c.Doc == nil || c.scale <= 0 || len(c.tops) != len(c.Doc.Pages) {
		return
	}
	if c.studyMarks == nil {
		c.studyMarks = make(map[*document.Page]studyMarkCache)
	}
	first := sort.Search(len(c.tops), func(i int) bool {
		return c.off.Y+(c.tops[i]+c.Doc.Pages[i].Height)*c.scale >= 0
	})
	for i := first; i < len(c.tops); i++ {
		p := c.Doc.Pages[i]
		origin := c.off.Add(c.pageOrigin(i).Mul(c.scale))
		if origin.Y > float32(c.view.Y) {
			break
		}
		entry, ok := c.studyMarks[p]
		if !ok || entry.version != p.Version {
			entry.version, entry.marks = p.Version, nil
			for _, l := range p.Layers {
				if l.Hidden {
					continue
				}
				for _, item := range l.Items {
					if e, ok := item.(*document.RawElement); ok {
						if link, ok := document.StudyLinkOf(e); ok {
							at, w, h := document.StudyLinkPosition(e)
							at.X, at.Y = max(0, min(p.Width, at.X)), max(0, min(p.Height, at.Y))
							w, h = max(0, min(p.Width-at.X, w)), max(0, min(p.Height-at.Y, h))
							entry.marks = append(entry.marks, StudyMark{p, l, e, link, at, w, h})
						}
					}
				}
			}
		}
		entry.seen = c.frame
		c.studyMarks[p] = entry
		for _, mark := range entry.marks {
			mark.Point = origin.Add(mark.Point.Mul(c.scale))
			mark.Width, mark.Height = mark.Width*c.scale, mark.Height*c.scale
			visit(mark)
		}
	}
	for p, v := range c.studyMarks {
		if v.seen != c.frame {
			delete(c.studyMarks, p)
		}
	}
}

// StudyPoint converts an explicitly chosen viewport point to this page.
// A different page or desk tap does not silently create a mark.
func (c *Canvas) StudyPoint(page *document.Page, at f32.Point) (f32.Point, bool) {
	if page == nil || c.pageIndex(page) < 0 || c.scale <= 0 {
		return f32.Point{}, false
	}
	p := c.local(page, at)
	return p, p.X >= 0 && p.X <= page.Width && p.Y >= 0 && p.Y <= page.Height
}

func (c *Canvas) ScrollToStudyAnchor(a document.StudyAnchor) bool {
	if c.Doc == nil {
		return false
	}
	i := a.Index(c.Doc.Pages)
	if i < 0 {
		return false
	}
	p := c.Doc.Pages[i]
	if b, ok := a.Region(); ok {
		c.studyFocus = studyFocus{page: p, box: b}
		c.CentreOn(p, b.Min.Add(b.Max).Mul(.5))
	} else {
		c.studyFocus = studyFocus{}
		c.CentreOn(p, f32.Pt(p.Width*.5, min(p.Height*.5, 160)))
	}
	return true
}

// ApplyStudyPDFView restores a saved view in an already open notebook.
func (c *Canvas) ApplyStudyPDFView(v marks.PDFView) {
	if c.reader == nil {
		return
	}
	c.reader.restore, c.reader.size, c.reader.manual = v, image.Point{}, v.Zoom > 0
	c.centreOn, c.zooming, c.scrolling = nil, false, false
	c.studyFocus = studyFocus{}
}

// AddStudyExcerpt appends editable text without overwriting handwriting.
func (c *Canvas) AddStudyExcerpt(text string, target document.StudyLink) bool {
	c.FinishText()
	i := c.Current()
	p := c.Doc.Pages[i]
	const margin = 40
	const size = 14
	w := p.Width - 2*margin
	if w <= 0 {
		return false
	}
	y := float32(margin)
	if b, ok := p.ContentBounds(); ok {
		y = max(y, b.Max.Y+26)
	}
	_, h := measureWrapped("Sans", size, text, w)
	if y+h+margin > p.Height {
		return false
	}
	layer := p.WritingLayer()
	if layer.Hidden {
		return false
	}
	ink := document.Black
	if p.DarkGround() {
		ink = document.White
	}
	e := document.NewText(f32.Pt(margin, y), size, ink, text)
	e.SetAttr("inkWidth", document.FormatNum(w))
	document.SetStudyLink(e, target)
	c.History.Do(c.Doc, &document.AddItem{Page: p, Layer: layer, Item: e})
	c.CentreOn(p, f32.Pt(p.Width/2, y))
	return true
}

type studyFocus struct {
	page  *document.Page
	box   document.Rect
	until time.Time
}

func (c *Canvas) StudyFocus(now time.Time) (image.Rectangle, time.Time) {
	f := c.studyFocus
	if f.page != nil && f.until.IsZero() {
		f.until = now.Add(1350 * time.Millisecond)
		c.studyFocus = f
	}
	if f.page == nil || !now.Before(f.until) {
		c.studyFocus = studyFocus{}
		return image.Rectangle{}, time.Time{}
	}
	min, max := c.toScreen(f.page, f.box.Min), c.toScreen(f.page, f.box.Max)
	r := image.Rect(int(min.X), int(min.Y), int(max.X), int(max.Y)).Intersect(image.Rectangle{Max: c.view})
	return r, f.until
}
