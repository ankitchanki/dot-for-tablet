package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"dot/internal/document"
)

type pdfPageNoteFingerprint struct {
	path string
	size int64
	mod  time.Time
	sum  [32]byte
}

func fingerprintPageNotes(path string, cached pdfPageNoteFingerprint) (pdfPageNoteFingerprint, error) {
	f, err := os.Open(path)
	if err != nil {
		return pdfPageNoteFingerprint{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return pdfPageNoteFingerprint{}, err
	}
	if !info.Mode().IsRegular() {
		return pdfPageNoteFingerprint{}, errors.New("not a local PDF")
	}
	if cached.path == path && cached.size == info.Size() && cached.mod.Equal(info.ModTime()) {
		return cached, nil
	}
	finger := pdfPageNoteFingerprint{path: path, size: info.Size(), mod: info.ModTime()}
	h := sha256.New()
	count, err := io.Copy(h, f)
	if err != nil {
		return pdfPageNoteFingerprint{}, err
	}
	now, err := f.Stat()
	if err != nil {
		return pdfPageNoteFingerprint{}, err
	}
	if count != info.Size() || now.Size() != info.Size() || !now.ModTime().Equal(info.ModTime()) {
		return pdfPageNoteFingerprint{}, errors.New("PDF changed while opening notes")
	}
	h.Sum(finger.sum[:0])
	return finger, nil
}

func pdfPageNotesFile(f pdfPageNoteFingerprint, page int) (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if root == "" || page < 0 {
		return "", errors.New("invalid page notes path")
	}
	// A fixed-length digest and a verified index, never an input pathname.
	return filepath.Join(root, "dot", "page-notes", hex.EncodeToString(f.sum[:]), fmt.Sprintf("page-%d.dott", page+1)), nil
}

var pageNoteCreate sync.Mutex

func readPDFPageNotes(path string) (*document.Document, error) {
	pageNoteCreate.Lock()
	defer pageNoteCreate.Unlock()
	d, err := document.OpenFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if d != nil {
		return d, nil
	}
	// Start with blank A4 and three paper guides, never change an existing note.
	a4 := document.PaperSizes[0]
	d = &document.Document{Pages: []*document.Page{document.NewPage(a4.W, a4.H, document.StyleStudyMargins, document.White)}}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if err := reserveNotebookSave(path)(d); err != nil {
		return nil, err
	}
	return d, nil
}
