package ui

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const readerShareMaxBytes = 96 << 20

// Put only the new rendered copy into Android's private share cache. A
// random filename never contains user text and isn't discoverable by recipients.
func stageReaderShare(dir string, data []byte) (path string, err error) {
	if len(data) == 0 || len(data) > readerShareMaxBytes {
		return "", errors.New("empty PDF or exceeds the 96 MB share limit; choose fewer pages")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	path = filepath.Join(dir, hex.EncodeToString(id[:])+".pdf")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	n, err := f.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err := errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func readerShareName(name string) string {
	name = strings.TrimSpace(strings.TrimSuffix(filepath.Base(name), ".pdf"))
	r := make([]rune, 0, 85)
	for _, c := range name {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) || strings.ContainsRune(`/\:`, c) {
			continue
		}
		r = append(r, c)
		if len(r) >= 80 {
			break
		}
	}
	if name := strings.TrimSpace(string(r)); name != "" && name != "." && name != ".." {
		return name + ".pdf"
	}
	return "Dot notebook.pdf"
}

func (a *App) shareRenderedPDF(request *exportRequest, data []byte, generation uint64) {
	a.async(func() func() {
		dir, err := readerShareDirectory()
		var path string
		if err == nil {
			path, err = stageReaderShare(dir, data)
		}
		return func() {
			s := &a.exportUI
			s.picking = false
			pages, _ := a.exportPages()
			if s.generation != generation || !s.on || a.home || pages == nil || a.exportKey(pages) != request.key {
				if path != "" {
					_ = os.Remove(path)
				}
				return
			}
			if err != nil {
				a.notify("Couldn't prepare the PDF to share: " + err.Error())
				return
			}
			if err := openReaderSharesheet(path, readerShareName(request.name)); err != nil {
				_ = os.Remove(path)
				a.notify("Couldn't open Android Share. Try Export instead.")
				return
			}
			a.resetExport()
		}
	})
}
