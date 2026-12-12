package canvas

import (
	"dot/internal/document"

	"gioui.org/f32"
)

// SelectedHighlight identifies the source before selection is cleared.
// A multi-selection is deliberately ambiguous: ask the reader to pick one.
func (c *Canvas) SelectedHighlight() (*document.Page, document.Rect, bool) {
	if c.sel == nil || len(c.sel.items) != 1 || c.sel.lifted {
		return nil, document.Rect{}, false
	}
	it := c.sel.items[0].item
	if !document.IsHighlight(it) {
		return nil, document.Rect{}, false
	}
	r, ok := document.ItemBounds(it)
	return c.sel.page, r, ok
}

// JumpToRecallSource centres the original highlight location without
// resetting zoom. Even if ink was erased after authoring, the card still
// points to the page and region originally used as evidence.
func (c *Canvas) JumpToRecallSource(card document.RecallCard) bool {
	i := document.LinkedPage(c.Doc.Pages, card.Source)
	if i < 0 {
		return false
	}
	p := c.Doc.Pages[i]
	c.zooming, c.scrolling, c.flickLeft = false, false, 0
	c.ClearSelection()
	c.CentreOn(p, f32.Pt(min(card.X, p.Width), min(card.Y, p.Height)))
	return true
}
