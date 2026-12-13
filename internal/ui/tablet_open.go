//go:build (android && dottablet) || tabletpreview

package ui

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"dot/internal/diagnostics"

	"gioui.org/app"
)

type sharedDocument struct {
	stream     io.ReadCloser
	name, mime string
	drop       bool
}

// Android can deliver a VIEW before the first frame or during another open.
// Bounded and FIFO; the app owns exactly one Android window.
type documentQueue struct {
	files  chan sharedDocument
	window atomic.Pointer[app.Window]
}

var documentInbox = documentQueue{files: make(chan sharedDocument, 4)}

func (q *documentQueue) offer(d sharedDocument) bool {
	select {
	case q.files <- d:
		if w := q.window.Load(); w != nil {
			w.Invalidate()
		}
		return true
	default:
		d.stream.Close()
		return false
	}
}

func (a *App) pollTabletOpen() {
	if documentInbox.window.Load() != a.w {
		documentInbox.window.Store(a.w)
	}
	documentInbox.poll(a)
}

func (q *documentQueue) poll(a *App) {
	if a.homeUI.saving || a.loading != "" || len(q.files) == 0 || len(a.saving) != 0 {
		return
	}
	d := <-q.files // one consumer: the frame loop
	if d.drop {
		a.openDropped(d)
		return
	}
	dir, format := a.cfg.Dir(), a.newExt()
	a.loading = "shared document"
	a.redraw() // the import starts after the frame has been submitted
	a.async(func() func() {
		defer d.stream.Close()
		done := a.openShared(d, dir, format)
		return func() {
			a.loading = ""
			done()
		}
	})
}

func sharedName(name, mime string) (string, error) {
	mime, _, _ = strings.Cut(mime, ";")
	mime = strings.ToLower(strings.TrimSpace(mime))
	var suffix string
	switch mime {
	case "text/html", "application/xhtml+xml":
		suffix = ".html"
	case "text/markdown", "text/x-markdown":
		suffix = ".md"
	case "text/plain":
		suffix = ".txt"
	case "application/epub+zip":
		suffix = ".epub"
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		suffix = ".docx"
	case "application/pdf":
		suffix = ".pdf"
	default:
		return "", errors.New("choose HTML, Markdown, TXT, PDF, EPUB or DOCX")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Imported document"
	}
	ext := strings.ToLower(filepath.Ext(name))
	// A provider may supply an extensionless name, or use text/plain
	// for Markdown/HTML. Never turn unrelated formats into notebooks.
	switch ext {
	case "":
		name += suffix
	case ".htm", ".html", ".xhtml":
		if suffix == ".txt" {
			suffix = ".html"
		}
		if suffix != ".html" {
			return "", errors.New("file type doesn't match HTML")
		}
	case ".md", ".markdown":
		if suffix == ".txt" {
			suffix = ".md"
		}
		if suffix != ".md" {
			return "", errors.New("file type doesn't match Markdown")
		}
	default:
		if ext != suffix {
			return "", errors.New("file type and extension don't match")
		}
	}
	return safeImportStem(name) + suffix, nil
}

const sharedPDFLimit = 128 << 20

func (a *App) openShared(d sharedDocument, dir, format string) func() {
	fail := func(msg string) func() { return func() { a.notify("Couldn't open: " + msg) } }
	// "Open with" makes a separate notebook. Only an intentional drop
	// on the canvas can insert a picture into the document already open.
	if sharedImageFormat(d.mime) != "" {
		data, width, height, err := prepareDroppedImage(d.stream, d.mime)
		if err != nil {
			return fail(err.Error())
		}
		return func() {
			a.switchToImport(func() {
				a.setDocument(newFromDefaults(a.cfg), "")
				a.home = false
				a.cv.InsertPreparedImageAtPageCenter(data, width, height)
			})
		}
	}
	name, err := sharedName(d.name, d.mime)
	if err != nil {
		return fail(err.Error())
	}
	if filepath.Ext(name) != ".pdf" {
		if fn := a.importTextNote(d.stream, name, dir, format); fn != nil {
			return fn
		}
		return fail("unsupported note format")
	}

	started := time.Time{}
	if diagnostics.Active() {
		started = time.Now()
		diagnostics.Event("pdf.intent.begin", time.Time{}, false)
	}
	path, err := streamSharedPDF(d.stream, filepath.Join(dir, ".pdfs"), name, sharedPDFLimit)
	if !started.IsZero() {
		diagnostics.Event("pdf.intent.copy", started, err != nil)
	}
	if err != nil {
		return fail(err.Error())
	}
	return func() {
		a.switchToImport(func() { a.openPDF(path) })
	}
}

// Bound memory even for a pipe with unknown length. Publish the complete,
// closed private file without overwriting a different PDF of the same name.
// Existing .pdfs copies stay reusable with their own annotated notebooks.
func streamSharedPDF(src io.Reader, dir, name string, limit int64) (string, error) {
	var header [5]byte
	if _, err := io.ReadFull(src, header[:]); err != nil || string(header[:]) != "%PDF-" {
		return "", errors.New("not a PDF")
	}
	failed := errors.New("couldn't keep a local copy of this PDF")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", failed
	}
	temp, err := os.CreateTemp(dir, ".opening-*")
	if err != nil {
		return "", failed
	}
	defer os.Remove(temp.Name())
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(temp, sum), io.LimitReader(io.MultiReader(bytes.NewReader(header[:]), src), limit+1))
	if err = errors.Join(err, temp.Close()); err != nil {
		return "", failed
	}
	if n > limit {
		return "", errors.New("PDF exceeds 128 MiB")
	}
	for i := 1; i <= 999; i++ {
		dst := filepath.Join(dir, name)
		if i > 1 {
			dst = filepath.Join(dir, fmt.Sprintf("%s %d.pdf", strings.TrimSuffix(name, ".pdf"), i))
		}
		// Publish only the complete file, and never replace an existing PDF.
		if err := publishSharedPDF(temp.Name(), dst); err == nil {
			return dst, nil
		} else if !errors.Is(err, os.ErrExist) {
			return "", failed
		}
		info, err := os.Lstat(dst)
		if err != nil {
			return "", failed
		}
		if !info.Mode().IsRegular() || info.Size() != n {
			continue
		}
		old, err := os.Open(dst)
		if err != nil {
			return "", failed
		}
		digest := sha256.New()
		_, err = io.Copy(digest, io.LimitReader(old, n+1))
		if err = errors.Join(err, old.Close()); err != nil {
			return "", failed
		}
		if bytes.Equal(digest.Sum(nil), sum.Sum(nil)) {
			return dst, nil
		}
	}
	return "", errors.New("too many PDFs with the same name")
}
