package ui

import (
	"context"
	"image"
	"time"

	"gioui.org/op"
	"gioui.org/op/paint"

	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/pdf"
)

type readerSharpPeek struct {
	page                *document.Page
	version, generation uint64
	target, size        image.Point
	deadline            time.Time
	cancel              context.CancelFunc
	image               paint.ImageOp
	loading, started    bool
}

func (s *readerSharpPeek) clear() {
	if s.cancel != nil {
		s.cancel()
	}
	*s = readerSharpPeek{generation: s.generation + 1}
}

func (a *App) requestReaderSharpPeek(gtx C, p *document.Page, space image.Point) {
	s := &a.pagesPopup.sharp
	target := sharpHoverSize(space)
	if s.page != p || s.version != p.Version || s.target != target {
		s.clear()
		s.page, s.version, s.target, s.deadline = p, p.Version, target, gtx.Now.Add(145*time.Millisecond)
		s.loading = true
	}
	if s.started {
		return
	}
	if gtx.Now.Before(s.deadline) {
		gtx.Execute(op.InvalidateCmd{At: s.deadline})
		return
	}
	select {
	case sharpHoverSlot <- struct{}{}:
	default:
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(150 * time.Millisecond)})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	s.cancel, s.started = cancel, true
	generation, snapshot := s.generation, p.Snapshot()
	a.async(func() func() {
		defer func() { <-sharpHoverSlot }()
		var annotated bool
		for _, l := range snapshot.Layers {
			annotated = annotated || !l.Hidden && len(l.Items) > 0
		}
		var img image.Image
		var err error
		if annotated {
			img, err = export.SharpPreview(ctx, snapshot, target.X, target.Y)
		} else {
			img, err = pdf.RenderPreview(ctx, snapshot.Background.PDFPath, snapshot.Background.PDFPage, target.X, target.Y)
		}
		ctxErr := ctx.Err()
		cancel()
		return func() {
			s := &a.pagesPopup.sharp
			if s.generation != generation || s.page != p || p.Version != s.version || a.home || !a.showPages {
				return
			}
			s.loading = false
			if err == nil && ctxErr == nil && img != nil {
				s.image, s.size = paint.NewImageOp(img), img.Bounds().Size()
			}
		}
	})
}
