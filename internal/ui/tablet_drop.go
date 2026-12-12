//go:build (android && dottablet) || tabletpreview

package ui

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/webp"
)

const dropImageBytes = 24 << 20
const dropImagePixels = 12 * 1024 * 1024

type dropPNGBuffer struct{ bytes.Buffer }

func (b *dropPNGBuffer) Write(p []byte) (int, error) {
	if len(p) > dropImageBytes-b.Len() {
		return 0, errors.New("image is too large after conversion")
	}
	return b.Buffer.Write(p)
}

func sharedImageFormat(mime string) string {
	mime, _, _ = strings.Cut(mime, ";")
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpeg"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	default:
		return ""
	}
}

func prepareDroppedImage(src io.Reader, mime string) (data []byte, width, height int, err error) {
	format := sharedImageFormat(mime)
	if format == "" {
		return nil, 0, 0, errors.New("drop a PDF, JPEG, PNG, GIF or WebP image")
	}
	raw, err := io.ReadAll(io.LimitReader(src, dropImageBytes+1))
	if err != nil || len(raw) > dropImageBytes {
		return nil, 0, 0, errors.New("couldn't read image within the 24 MiB limit")
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || kind != format {
		return nil, 0, 0, errors.New("image data doesn't match the shared file type")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > dropImagePixels/cfg.Height {
		return nil, 0, 0, errors.New("image dimensions exceed the 12-megapixel limit")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
		return nil, 0, 0, errors.New("couldn't decode the shared image")
	}
	if kind == "png" {
		return raw, cfg.Width, cfg.Height, nil
	}
	var b dropPNGBuffer
	if err := png.Encode(&b, img); err != nil {
		return nil, 0, 0, err
	}
	return b.Bytes(), cfg.Width, cfg.Height, nil
}

// Drops affect the selected tab, not whichever half happens to finish the
// import first. Opening a second PDF never tears down an active study pair.
func (a *App) openDropped(d sharedDocument) {
	p := a
	if a.pane != nil && a.paneActive {
		p = a.pane
	}
	reject := func(msg string) {
		a.notify(msg)
		if a.pane != nil {
			a.pane.notify(msg)
		}
		a.redraw()
	}
	mime, _, _ := strings.Cut(d.mime, ";")
	mime = strings.ToLower(strings.TrimSpace(mime))
	isPDF := mime == "application/pdf"
	if isPDF && a.pageNotesActive() {
		d.stream.Close()
		reject("Close page notes before opening another PDF.")
		return
	}
	if p != a && (p.loading != "" || p.homeUI.saving || len(p.saving) != 0) {
		d.stream.Close()
		reject("Wait for the selected tab to finish opening or saving its file.")
		return
	}
	home, doc := p.home, p.doc
	page := doc.Pages[p.cv.Current()]
	dir := p.cfg.Dir()
	a.loading = "dropped file"
	a.async(func() func() {
		defer d.stream.Close()
		var data []byte
		var path string
		var width, height int
		var err error
		if isPDF {
			var name string
			name, err = sharedName(d.name, mime)
			if err == nil {
				path, err = streamSharedPDF(d.stream, filepath.Join(dir, ".pdfs"), name, sharedPDFLimit)
			}
		} else {
			data, width, height, err = prepareDroppedImage(d.stream, mime)
		}
		return func() {
			if a.loading != "dropped file" {
				reject("The original drop tab changed. Drop the file again.")
				return
			}
			a.loading = ""
			if err != nil {
				reject("Couldn't import drop: " + err.Error())
				return
			}
			if p != a && a.pane != p || p.doc != doc || p.home != home || p.loading != "" ||
				!isPDF && doc.Pages[p.cv.Current()] != page || isPDF && a.pageNotesActive() {
				reject("The original drop tab or page changed. Drop the file again.")
				return
			}
			if isPDF {
				p.finishPDFSticky(false)
				if !p.rememberPDF(nil) {
					reject(p.toast)
					return
				}
				p.switchToImport(func() { p.openPDF(path) })
				return
			}
			if home {
				p.switchToImport(func() {
					p.setDocument(newFromDefaults(p.cfg), "")
					p.home = false
					p.cv.InsertPreparedImageAtPageCenter(data, width, height)
				})
				return
			}
			p.cv.FinishText()
			p.cv.InsertPreparedImage(data, width, height)
		}
	})
}
