package canvas

import (
	"image"
	"math"
	"sort"

	"dot/internal/document"
)

// VisitVisiblePDFPageTops visits only on-screen source pages whose top edge
// can hold a page button. It never touches raster, text or annotation caches.
func (c *Canvas) VisitVisiblePDFPageTops(visit func(*document.Page, image.Rectangle)) {
	if c.Doc == nil || c.scale <= 0 || len(c.tops) != len(c.Doc.Pages) {
		return
	}
	first := sort.Search(len(c.tops), func(i int) bool {
		return c.off.Y+c.tops[i]*c.scale >= 0
	})
	for i := first; i < len(c.tops); i++ {
		p := c.Doc.Pages[i]
		origin := c.off.Add(c.pageOrigin(i).Mul(c.scale))
		if origin.Y >= float32(c.view.Y) {
			break
		}
		if p.Background.Type != "pdf" || p.Background.PDFPath == "" {
			continue
		}
		edge := func(f float32, n int) int { return int(math.Floor(float64(max(0, min(f, float32(n)))))) }
		rect := image.Rect(edge(origin.X, c.view.X), edge(origin.Y, c.view.Y),
			edge(origin.X+p.Width*c.scale, c.view.X), edge(origin.Y+p.Height*c.scale, c.view.Y))
		if !rect.Empty() {
			visit(p, rect)
		}
	}
}

// CopyTextDraft records an active, uncommitted editor into a detached save
// snapshot. The live editor keeps its focus, cursor and undo history.
func (c *Canvas) CopyTextDraft(snapshot *document.Document) bool {
	draft := c.editing
	if draft == nil || snapshot == nil {
		return false
	}
	i := c.pageIndex(draft.page)
	if i < 0 || i >= len(snapshot.Pages) {
		return false
	}
	page := snapshot.Pages[i]
	for n, layer := range draft.page.Layers {
		if layer != draft.layer || n >= len(page.Layers) {
			continue
		}
		if cmd := draft.command(c.editor.Text(), page, page.Layers[n]); cmd != nil {
			cmd.Apply(snapshot)
			return true
		}
		break
	}
	return false
}
