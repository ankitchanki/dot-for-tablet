package canvas

import (
	"dot/internal/document"
	"gioui.org/f32"
	"sort"
)

type PDFSticky struct {
	Page   *document.Page
	Layer  *document.Layer
	Item   *document.RawElement
	Pixels f32.Point
}

func (c *Canvas) CanAddPDFSticky() bool {
	return c.Doc != nil && len(c.Doc.Pages) != 0 && c.Doc.Pages[c.Current()].Background.Type == "pdf"
}

// AddPDFSticky creates a note on the visible part of the nearest PDF page.
func (c *Canvas) AddPDFSticky() PDFSticky {
	if !c.CanAddPDFSticky() || c.scale <= 0 {
		return PDFSticky{}
	}
	page := c.Doc.Pages[c.Current()]
	layer := page.WritingLayer()
	if layer.Hidden {
		return PDFSticky{}
	}
	at := c.local(page, f32.Pt(float32(c.view.X)*0.58, float32(c.view.Y)*0.42))
	// If the reader adds several notes at the same viewport, stagger their
	// anchors so each marker can be reached without first moving the top one.
	old := c.stickiesFor(page)
	pos := document.ClampSticky(at, page)
	for i := 0; i < 8; i++ {
		clear := true
		for _, n := range old {
			d := c.PDFStickyScreen(n, n.Pixels).Sub(c.toScreen(page, pos))
			if d.X*d.X+d.Y*d.Y < 48*48 {
				clear = false
				break
			}
		}
		if clear {
			break
		}
		shift := float32(56*(i+1)) / c.scale
		pos = document.ClampSticky(at.Add(f32.Pt(0, shift)), page)
	}
	item := document.NewSticky(pos, 0, "")
	c.History.Do(c.Doc, &document.AddItem{Page: page, Layer: layer, Item: item})
	return PDFSticky{Page: page, Layer: layer, Item: item, Pixels: c.toScreen(page, document.StickyPosition(item, page))}
}

// VisitPDFStickies measures only visible pages and uses an unscaled hit
// target so marks remain reachable even when zoomed far out.
func (c *Canvas) VisitPDFStickies(visit func(PDFSticky)) {
	if c.Doc == nil || c.scale <= 0 || len(c.tops) != len(c.Doc.Pages) {
		return
	}
	first := sort.Search(len(c.tops), func(i int) bool {
		return c.off.Y+(c.tops[i]+c.Doc.Pages[i].Height)*c.scale >= 0
	})
	for i := first; i < len(c.tops); i++ {
		page := c.Doc.Pages[i]
		y := c.off.Y + c.tops[i]*c.scale
		if y > float32(c.view.Y) {
			break
		}
		if page.Background.Type != "pdf" {
			continue
		}
		origin := c.off.Add(c.pageOrigin(i).Mul(c.scale))
		if origin.X > float32(c.view.X) || origin.X+page.Width*c.scale < 0 {
			continue
		}
		for _, n := range c.stickiesFor(page) {
			n.Pixels = origin.Add(n.Pixels.Mul(c.scale))
			visit(n)
		}
	}
	for page, cached := range c.stickyCache {
		if cached.seen != c.frame {
			delete(c.stickyCache, page)
		}
	}
}

type pdfStickyCache struct {
	version, seen uint64
	notes         []PDFSticky
}

func (c *Canvas) stickiesFor(p *document.Page) []PDFSticky {
	// Retain only visible pages' marker geometry, not copies of ink. Even
	// very heavily annotated PDFs do not rescan their layers while panning.
	cache, ok := c.stickyCache[p]
	if !ok || cache.version != p.Version {
		cache.version = p.Version
		cache.notes = nil
		for _, layer := range p.Layers {
			if layer.Hidden {
				continue
			}
			for _, it := range layer.Items {
				if item, ok := it.(*document.RawElement); ok && item.Name == document.StickyName {
					cache.notes = append(cache.notes, PDFSticky{p, layer, item, document.StickyPosition(item, p)})
				}
			}
		}
	}
	cache.seen = c.frame
	if c.stickyCache == nil {
		c.stickyCache = make(map[*document.Page]pdfStickyCache)
	}
	c.stickyCache[p] = cache
	return cache.notes
}

func (c *Canvas) PDFStickyStillPresent(n PDFSticky) bool {
	if n.Item == nil || c.pageIndex(n.Page) < 0 {
		return false
	}
	for _, l := range n.Page.Layers {
		if n.Layer != l {
			continue
		}
		for _, item := range l.Items {
			if item == n.Item {
				return true
			}
		}
	}
	return false
}

func (c *Canvas) PDFStickyDrag(n PDFSticky, delta f32.Point) f32.Point {
	pos := document.StickyPosition(n.Item, n.Page)
	if c.scale <= 0 {
		return pos
	}
	return document.ClampSticky(pos.Add(delta.Div(c.scale)), n.Page)
}

func (c *Canvas) PDFStickyScreen(n PDFSticky, pos f32.Point) f32.Point {
	return c.toScreen(n.Page, pos)
}

// Keep item replacements immutable for background notebook snapshots.
func (c *Canvas) ReplacePDFSticky(n PDFSticky, pos f32.Point, color int, body string) PDFSticky {
	if !c.PDFStickyStillPresent(n) {
		return PDFSticky{}
	}
	pos = document.ClampSticky(pos, n.Page)
	if pos == document.StickyPosition(n.Item, n.Page) && color == document.StickyColorIndex(n.Item) && body == n.Item.Text() {
		return n
	}
	item := document.NewSticky(pos, color, body)
	if word, box := document.StickyWord(n.Item); word != "" {
		document.SetStickyWord(item, word, box)
	}
	return c.replaceSticky(n, item, pos)
}

func (c *Canvas) AnchorPDFSticky(n PDFSticky, word string, box document.Rect) PDFSticky {
	if !c.PDFStickyStillPresent(n) {
		return PDFSticky{}
	}
	box.Min.X, box.Min.Y = max(0, box.Min.X), max(0, box.Min.Y)
	box.Max.X, box.Max.Y = min(n.Page.Width, box.Max.X), min(n.Page.Height, box.Max.Y)
	if word != "" && (box.Min.X >= box.Max.X || box.Min.Y >= box.Max.Y) {
		return n
	}
	if w, r := document.StickyWord(n.Item); w == word && r == box {
		return n
	}
	item := n.Item.Clone()
	document.SetStickyWord(item, word, box)
	return c.replaceSticky(n, item, document.StickyPosition(item, n.Page))
}

func (c *Canvas) replaceSticky(n PDFSticky, item *document.RawElement, pos f32.Point) PDFSticky {
	c.History.Do(c.Doc, &document.Splice{Page: n.Page, Layer: n.Layer, Old: n.Item, New: []document.Item{item}})
	n.Item, n.Pixels = item, c.toScreen(n.Page, pos)
	return n
}

func (c *Canvas) DeletePDFSticky(n PDFSticky) {
	if c.PDFStickyStillPresent(n) {
		c.History.Do(c.Doc, &document.RemoveItem{Page: n.Page, Layer: n.Layer, Item: n.Item})
	}
}
