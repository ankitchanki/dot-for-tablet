//go:build (android && dottablet) || tabletpreview

package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"dot/internal/export"
	"gioui.org/x/explorer"
)

const pngZipMaxArchiveBytes = 1 << 30

func (a *App) exportReaderPNGZip() {
	s := &a.readerExportUI
	if s.pngZipBusy {
		a.notify("A PNG ZIP export is already in progress")
		return
	}
	if a.home || len(a.doc.Pages) == 0 {
		return
	}
	a.cv.FinishText()
	a.finishPDFSticky(false)
	pages, name := a.doc.Snapshot().Pages, a.baseName()
	create := a.exp.CreateFile
	s.pngZipBusy = true
	a.notify(fmt.Sprintf("Preparing PNGs for %d pages…", len(pages)))
	a.async(func() func() {
		n, err := stagePNGZip(name, create, func(w io.Writer) (int, error) {
			return export.PNGZip(context.Background(), w, pages, name)
		})
		return func() {
			s.pngZipBusy = false
			if errors.Is(err, explorer.ErrUserDecline) {
				return
			}
			if err != nil {
				a.notify("Export failed: " + err.Error())
				return
			}
			a.notify(fmt.Sprintf("Exported %d %s as PNG ZIP", n, plural(n, "page")))
		}
	})
}

// Stage the finished ZIP in a private temp file before opening Android's
// picker. The archive does not accumulate in RAM, and a failed render
// cannot leave an incomplete export at the chosen destination.
func stagePNGZip(name string, create func(string) (io.WriteCloser, error), build func(io.Writer) (int, error)) (int, error) {
	f, err := os.CreateTemp("", "dot-png-export-*.zip")
	if err != nil {
		return 0, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	n, err := build(&pngZipLimitedWriter{w: f, left: pngZipMaxArchiveBytes})
	if err != nil {
		return 0, err
	}
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	out, err := create(name + " PNG.zip")
	if err != nil {
		return 0, err
	}
	_, err = io.CopyN(out, io.NewSectionReader(f, 0, info.Size()), info.Size())
	if err := errors.Join(err, out.Close()); err != nil {
		return 0, err
	}
	return n, nil
}

type pngZipLimitedWriter struct {
	w    io.Writer
	left int64
}

func (w *pngZipLimitedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.left {
		return 0, errors.New("the PNG ZIP exceeds 1 GB; export a PDF instead")
	}
	n, err := w.w.Write(p)
	w.left -= int64(n)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}
