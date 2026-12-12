package ui

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/marks"
	"dot/internal/pdf"
)

type studyFile struct{ rel, name string }

const maxStudyFiles = 768

func studyRelative(root, path string) (string, bool) {
	r, err := filepath.Rel(root, path)
	return r, err == nil && r != "." && filepath.IsLocal(r)
}

func studyFileOK(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".dott", ".ink", ".xopp", ".pdf":
		return true
	}
	return false
}

// Even links inside imported notebooks cannot navigate outside Dot's
// library, including by symbolic link. Never pass them to a URL handler.
func studyResolve(root, rel string) (string, error) {
	if !filepath.IsLocal(rel) || !studyFileOK(rel) {
		return "", errors.New("not a library file")
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	path, err := filepath.EvalSymlinks(filepath.Join(base, rel))
	if err != nil {
		return "", err
	}
	if _, ok := studyRelative(base, path); !ok {
		return "", errors.New("file outside library")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("not a regular library file")
	}
	return path, nil
}

func studyCatalog(root string) []studyFile {
	files := []studyFile{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, ok := studyRelative(root, p)
		if d.IsDir() {
			if p != root && (!ok || skipFolder(d.Name()) || strings.HasPrefix(d.Name(), ".") || strings.Count(rel, string(filepath.Separator)) > 5) {
				return filepath.SkipDir
			}
			return nil
		}
		if !ok || !d.Type().IsRegular() || !studyFileOK(p) || hiddenPDF(p) {
			return nil
		}
		if len(files) == maxStudyFiles {
			return fs.SkipAll
		}
		files = append(files, studyFile{rel, d.Name()})
		return nil
	})
	slices.SortFunc(files, func(a, b studyFile) int { return strings.Compare(strings.ToLower(a.rel), strings.ToLower(b.rel)) })
	return files
}

type studyDoc struct {
	doc        *document.Document
	path       string
	page       int
	annotation bool
}

func openStudyDoc(root string, link document.StudyLink) (studyDoc, error) {
	first, directErr := openStudyFile(root, link)
	if link.Anchor.PageID == "" || !filepath.IsLocal(link.Path) || !studyFileOK(link.Path) {
		return first, directErr
	}
	// Prefer no result to a silent jump to the wrong document. A .dott
	// copied after a rename can share page IDs, so check all plausible
	// file names before following an anchored link.
	var found studyDoc
	if directErr == nil {
		found = first
	}
	base, err := filepath.Abs(root)
	if err != nil {
		return first, directErr
	}
	canonical, err := filepath.EvalSymlinks(base)
	if err != nil {
		return first, directErr
	}
	for _, hint := range marks.StudyMoveCandidates(filepath.Join(base, link.Path)) {
		rel, ok := studyRelative(base, hint)
		if !ok {
			rel, ok = studyRelative(canonical, hint)
		}
		if !ok || !studyFileOK(rel) || strings.EqualFold(filepath.Ext(rel), ".pdf") {
			continue // raw PDF pages do not have persisted IDs
		}
		candidate, err := openStudyFile(root, document.StudyLink{Path: rel, Anchor: link.Anchor})
		if err != nil || found.path == candidate.path {
			continue
		}
		if found.path != "" {
			return studyDoc{}, errors.New("linked page matches more than one notebook")
		}
		found = candidate
	}
	if found.path != "" {
		return found, nil
	}
	return first, directErr
}

func openStudyFile(root string, link document.StudyLink) (studyDoc, error) {
	path, err := studyResolve(root, link.Path)
	if err != nil {
		return studyDoc{}, err
	}
	if strings.EqualFold(filepath.Ext(path), ".pdf") {
		sizes, e := pdf.PageSizes(path)
		if e != nil {
			return studyDoc{}, e
		}
		d := document.NewPDFDocument(path, sizes)
		i := link.Anchor.Index(d.Pages)
		if i < 0 {
			return studyDoc{}, errors.New("target page not found")
		}
		return studyDoc{d, path, i, false}, nil
	}
	d, err := document.OpenFile(path)
	if err != nil {
		return studyDoc{}, err
	}
	i := link.Anchor.Index(d.Pages)
	if i < 0 {
		return studyDoc{}, errors.New("target page not found")
	}
	return studyDoc{d, path, i, true}, nil
}

type studyPeekData struct {
	img    image.Image
	sample string
}

func studyPreview(open studyDoc) studyPeekData {
	p := open.doc.Pages[open.page]
	// Raw PDFs don't need a GPU context or notebook export merely for Peek.
	if !open.annotation && p.Background.Type == "pdf" {
		img, err := pdf.PreviewVisible(p.Background.PDFPath, p.Background.PDFPage)
		if err == nil && img != nil {
			return studyPeekData{img: img}
		}
	}
	img, _ := export.Thumbnail(p, 304, 360)
	if img == nil {
		img = studyInkPreview(p)
	}
	for _, l := range p.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			e, ok := it.(*document.RawElement)
			if ok && e.Name == "text" {
				runes := []rune(strings.Join(strings.Fields(e.Text()), " "))
				if len(runes) > 140 {
					return studyPeekData{img, string(runes[:140]) + "…"}
				}
				if len(runes) > 0 {
					return studyPeekData{img, string(runes)}
				}
			}
		}
	}
	return studyPeekData{img: img}
}

type studyReturn struct {
	link      document.StudyLink
	view      marks.PDFView
	exactPDF  bool
	notes     document.StudyAnchor
	withNotes bool
	writing   bool
}

func (a *App) studyOpen(dest document.StudyLink, returning bool) {
	s := &a.studyLinks
	if a.isPane || a.loading != "" || a.path == "" || a.homeUI.saving {
		a.notify("Close Split View or finish opening the current file first.")
		return
	}
	root := a.cfg.Dir()
	path := a.path
	rel, ok := studyRelative(root, path)
	if !ok {
		a.notify("Save this notebook to Dot's library before following links.")
		return
	}
	anchor := document.StudyAnchor{Page: a.cv.Current(), PageID: a.doc.Pages[a.cv.Current()].ID}
	v, ready, _ := a.cv.PDFView()
	back := studyReturn{link: document.StudyLink{Path: rel, Anchor: anchor}, view: v, exactPDF: ready}
	if a.pageNotesActive() {
		for i, p := range a.doc.Pages {
			bg := p.Background
			if bg.Type == "pdf" && bg.PDFPath == a.pageNotes.source && bg.PDFPage+1 == a.pageNotes.page {
				back.notes, back.withNotes, back.writing = document.StudyAnchor{Page: i, PageID: p.ID}, true, a.pageNotes.narrowWriting
				break
			}
		}
	}
	var original studyReturn
	if returning {
		if len(s.history) == 0 {
			return
		}
		original = s.history[len(s.history)-1]
		dest = original.link
	}
	if a.pane != nil && !a.pageNotesActive() {
		a.notify("Close Split View before opening a study link.")
		return
	}
	same := filepath.Clean(rel) == filepath.Clean(dest.Path)
	anchored := dest.Anchor.PageID != ""
	renamed := anchored && len(marks.StudyMoveCandidates(path)) > 0
	if same && !renamed && (!anchored || dest.Anchor.Index(a.doc.Pages) >= 0) {
		if returning && original.exactPDF {
			a.cv.ApplyStudyPDFView(original.view)
		} else if !a.cv.ScrollToStudyAnchor(dest.Anchor) {
			a.notify("That linked page is no longer available.")
			return
		}
		if returning {
			s.history = s.history[:len(s.history)-1]
			a.restoreStudySplit(original)
		} else {
			s.push(back)
		}
		s.dismiss()
		a.redraw()
		return
	}
	if !a.closePageNotes() {
		return
	}
	a.cv.FinishText()
	a.finishPDFSticky(true)
	if a.saving[filepath.Clean(path)] && !a.doc.Dirty {
		a.notify("Finishing the current save. Try your link again in a moment.")
		return
	}
	if s.preview.loading {
		return
	}
	s.dismiss()
	a.loading = filepath.Base(dest.Path)
	doc, extension := a.doc, a.newExt()
	var save func(*document.Document) error
	var snap *document.Document
	if doc.Dirty {
		snap, save = doc.Snapshot(), reserveNotebookSave(path)
	}
	a.async(func() func() {
		var saveErr error
		if save != nil {
			saveErr = save(snap)
		}
		var target studyDoc
		var err error
		if saveErr == nil {
			target, err = openStudyDoc(root, dest)
			if err == nil && !target.annotation {
				target, err = prepareStudyRawNotebook(target, extension)
			}
		}
		return func() {
			a.loading = ""
			if a.doc != doc || a.path != path || a.home {
				return
			}
			if save != nil {
				a.savedUpTo(path, saveErr, "", snap.Edits)
			}
			if saveErr != nil {
				return
			}
			if err != nil {
				a.notify("Linked file or page is no longer available.")
				return
			}
			history := s.history
			a.setDocument(target.doc, target.path)
			s.history = history
			if returning {
				s.history = s.history[:len(s.history)-1]
				if original.exactPDF {
					a.cv.RestorePDFView(original.view)
				} else {
					a.cv.ScrollToStudyAnchor(original.link.Anchor)
				}
				a.restoreStudySplit(original)
			} else {
				s.push(back)
				dstAnchor := dest.Anchor
				dstAnchor.Page = target.page
				dstAnchor.PageID = target.doc.Pages[target.page].ID
				a.cv.ScrollToStudyAnchor(dstAnchor)
			}
			if !target.annotation {
				a.doSave(false, true)
			}
			a.redraw()
		}
	})
}

// Match an existing annotation notebook by content bytes, never by filename
// alone. When none exists, choose a bounded non-colliding save path.
func prepareStudyRawNotebook(raw studyDoc, extension string) (studyDoc, error) {
	stem := strings.TrimSuffix(raw.path, filepath.Ext(raw.path))
	source, err := fingerprintPageNotes(raw.path, pdfPageNoteFingerprint{})
	if err != nil {
		return studyDoc{}, err
	}
	for i := 1; i <= 120; i++ {
		p := stem + extension
		if i > 1 {
			p = stem + " (linked " + strconv.Itoa(i) + ")" + extension
		}
		info, statErr := os.Lstat(p)
		if errors.Is(statErr, os.ErrNotExist) {
			raw.path = p
			return raw, nil
		}
		if statErr != nil {
			return studyDoc{}, statErr
		}
		if !info.Mode().IsRegular() {
			continue
		}
		d, err := document.OpenFile(p)
		if err != nil {
			continue
		}
		b := d.Pages[0].Background
		if b.Type != "pdf" {
			continue
		}
		target, err := fingerprintPageNotes(b.PDFPath, pdfPageNoteFingerprint{})
		if err != nil || target.sum != source.sum {
			continue
		}
		for page, pp := range d.Pages {
			bg := pp.Background
			if bg.Type == "pdf" && bg.PDFPath == b.PDFPath && bg.PDFPage == raw.page {
				return studyDoc{d, p, page, true}, nil
			}
		}
		// The corresponding annotation notebook removed the linked PDF
		// page. Don't jump to a different page or overwrite the notebook.
		return studyDoc{}, fmt.Errorf("linked PDF page removed from its notebook")
	}
	return studyDoc{}, errors.New("couldn't find a free notebook path")
}

func (a *App) restoreStudySplit(back studyReturn) {
	if !back.withNotes {
		return
	}
	if i := back.notes.Index(a.doc.Pages); i >= 0 {
		a.openPDFPageNotesThen(a.doc.Pages[i], func(q *App) {
			a.pageNotes.narrowWriting = back.writing
			a.paneActive = back.writing
			// Width is restored by Study View; re-apply the source position
			// against that width on the first frame it uses it.
			if back.exactPDF {
				a.cv.ApplyStudyPDFView(back.view)
			}
		})
	}
}
