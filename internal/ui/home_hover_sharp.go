package ui

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/pdf"
	"gioui.org/op"
	"gioui.org/op/paint"
)

// Only one sharp hover render runs at a time across all app panes. A moved
// pen is never enqueued. Preview pixels stay only in the current hover.
var sharpHoverSlot = make(chan struct{}, 1)

const sharpHoverLimit = 1152

func sharpHoverSize(size image.Point) image.Point {
	return image.Pt(min(sharpHoverLimit, max(1, size.X*3/2)), min(sharpHoverLimit, max(1, size.Y*3/2)))
}

func (a *App) requestSharpHomePreview(gtx C, n *noteInfo, size image.Point) {
	p := &a.homeUI.penPreview
	target := sharpHoverSize(size)
	if p.sharpTarget == target {
		return
	}
	p.cancelSharp()
	select {
	case sharpHoverSlot <- struct{}{}:
	default:
		p.sharpLoading = true
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(150 * time.Millisecond)})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	p.sharpCancel = cancel
	p.sharpTarget = target
	p.sharpLoading = true
	seq, path, root, mod := p.sharpSeq, n.path, a.cfg.Dir(), n.mod
	a.async(func() func() {
		defer func() { <-sharpHoverSlot }()
		img, err := sharpHomeImage(ctx, root, path, mod, target)
		cancel()
		return func() {
			p := &a.homeUI.penPreview
			if p.sharpSeq != seq || p.note != n || !a.homePenPreviewAllowed() {
				return
			}
			p.sharpLoading = false
			if err == nil && img != nil {
				p.sharpImage, p.sharpSize = paint.NewImageOp(img), img.Bounds().Size()
			}
		}
	})
}

func sharpHomeImage(ctx context.Context, root, file string, mod time.Time, size image.Point) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(file) || size.X < 1 || size.Y < 1 || size.X > sharpHoverLimit || size.Y > sharpHoverLimit {
		return nil, errors.New("invalid hover preview file or geometry")
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	p, err := filepath.EvalSymlinks(file)
	if err != nil || !libraryUnder(root, p) {
		return nil, errors.New("not a Library file")
	}
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || !st.ModTime().Equal(mod) {
		return nil, errors.New("Library file changed")
	}
	if strings.EqualFold(filepath.Ext(file), ".pdf") {
		return pdf.RenderPreview(ctx, p, 0, size.X, size.Y)
	}
	// Input caps complement the pixel cap and prevent repeatedly parsing
	// a huge notebook on hover. Keep its already available thumbnail then.
	if st.Size() > 64<<20 || !document.IsDott(p) && !strings.EqualFold(filepath.Ext(p), ".xopp") && !strings.EqualFold(filepath.Ext(p), ".xoj") {
		return nil, errors.New("no sharp preview for this file")
	}
	page, err := document.ReadPreviewPage(root, p)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// A PDF stored in a .dott without visible ink can use the native
	// PDF renderer directly. No offscreen graphics context is required.
	if b := page.Background; b.Type == "pdf" && b.PDFPath != "" && !pageHasVisiblePreviewInk(page) {
		return pdf.RenderPreview(ctx, b.PDFPath, b.PDFPage, size.X, size.Y)
	}
	img, err := export.SharpPreview(ctx, page, size.X, size.Y)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	return img, err
}

func pageHasVisiblePreviewInk(p *document.Page) bool {
	for _, l := range p.Layers {
		if l != nil && !l.Hidden && len(l.Items) != 0 {
			return true
		}
	}
	return false
}
