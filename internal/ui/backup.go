package ui

import (
	"archive/zip"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/x/explorer"

	"dot/internal/document"
)

const (
	backupMarker            = "Dot notebook backup v1"
	maxArchiveBytes   int64 = 4 << 30
	maxExpandedBytes  int64 = 8 << 30
	maxArchiveEntries       = 10000
)

type backupFile struct {
	path   string
	info   fs.FileInfo
	source string
}

// Include all existing visible assets except known notebook-write temporaries
// and structurally identified backup archives (not every .zip in the library).
func backupFiles(dir string) ([]backupFile, int64, error) {
	return scanBackupFiles(dir, "")
}

func scanBackupFiles(dir, prefix string) (out []backupFile, size int64, err error) {
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		name := strings.ToLower(d.Name())
		if strings.HasSuffix(name, ".dott.tmp") || strings.HasSuffix(name, ".xopp.tmp") {
			return nil
		}
		if strings.HasSuffix(name, ".zip") && isDotBackup(p) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if prefix != "" {
			rel = filepath.Join(prefix, rel)
		}
		if len(out) >= maxArchiveEntries || info.Size() > maxExpandedBytes-size {
			return errors.New("the backup exceeds the local verification size limit")
		}
		out = append(out, backupFile{rel, info, p})
		size += info.Size()
		return nil
	})
	return out, size, err
}

func isDotBackup(p string) bool {
	// The ZIP comment follows the 22-byte end record. Check only the end
	// instead of loading untrusted central directories while listing files.
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	const n = 22 + len(backupMarker)
	var tail [n]byte
	info, err := f.Stat()
	if err != nil || info.Size() < int64(n) {
		return false
	}
	_, err = f.ReadAt(tail[:], info.Size()-int64(n))
	return err == nil && string(tail[:4]) == "PK\x05\x06" &&
		tail[20] == byte(len(backupMarker)) && tail[21] == 0 && string(tail[22:]) == backupMarker
}

func sameBackupFile(a, b fs.FileInfo) bool {
	return a.Mode().IsRegular() && b.Mode().IsRegular() && os.SameFile(a, b) &&
		a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func copyBackupFile(out io.Writer, filename string, f backupFile) error {
	changed := errors.New("a library file changed during backup; quit editing briefly and retry")
	info, err := os.Lstat(filename)
	if err != nil {
		return err
	}
	if !sameBackupFile(info, f.info) {
		return changed
	}
	in, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer in.Close()
	if info, err := in.Stat(); err != nil || !sameBackupFile(info, f.info) {
		return changed
	}
	if _, err := io.CopyN(out, in, f.info.Size()); err != nil {
		return err
	}
	next, err := os.Lstat(filename)
	if err != nil {
		return err
	}
	if !sameBackupFile(next, f.info) {
		return changed
	}
	return nil
}

func writeBackup(w io.Writer, dir string, files []backupFile) error {
	z := zip.NewWriter(w)
	if err := z.SetComment(backupMarker); err != nil {
		return err
	}
	for _, f := range files {
		h, err := zip.FileInfoHeader(f.info)
		if err != nil {
			return err
		}
		h.Name, h.Method = filepath.ToSlash(f.path), zip.Deflate
		out, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		src := f.source
		if src == "" {
			src = filepath.Join(dir, f.path)
		}
		if err := copyBackupFile(out, src, f); err != nil {
			return err
		}
	}
	return z.Close()
}

func withinBackupRoot(file, dir string) bool {
	rel, err := filepath.Rel(dir, file)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

type backupSave struct {
	owner         *App
	doc, snapshot *document.Document
	path          string
	save          func(*document.Document) error
}

func (a *App) backupWindow() *App {
	if a.backupParent != nil {
		return a.backupParent
	}
	if a.pageNotesParent != nil {
		return a.pageNotesParent
	}
	return a
}

func (a *App) backupPickerBusy() bool {
	root := a.backupWindow()
	for _, p := range []*App{root, root.pane} {
		if p != nil && (p.settingsUI.backing || p.settingsUI.verifyingBackup) {
			return true
		}
	}
	return false
}

func (a *App) planBackup(dir, pageNotes string) ([]backupSave, error) {
	root := a.backupWindow()
	var plan []backupSave
	paths := map[string]bool{}
	for _, p := range []*App{root, root.pane} {
		if p == nil || p.home || p.doc == nil {
			continue
		}
		p.cv.FinishText()
		p.finishPDFSticky(false)
		if !p.doc.Dirty && len(p.saving) == 0 {
			continue
		}
		dst := p.path
		if dst == "" {
			for candidate := range p.saving {
				dst = candidate
				break
			}
		}
		if dst == "" {
			dst = p.savePath()
		}
		dst = filepath.Clean(dst)
		if !withinBackupRoot(dst, dir) && (pageNotes == "" || !withinBackupRoot(dst, pageNotes)) {
			return nil, errors.New("an edited open notebook is outside the notebook folder; save a copy in the library before backing up")
		}
		if paths[dst] {
			return nil, errors.New("both panes are editing the same notebook; close one before backing up")
		}
		paths[dst] = true
		plan = append(plan, backupSave{owner: p, doc: p.doc, snapshot: p.doc.Snapshot(), path: dst})
	}
	for i := range plan {
		plan[i].save = reserveNotebookSave(plan[i].path)
	}
	return plan, nil
}

func (a *App) backUp() {
	s := &a.settingsUI
	if a.backupPickerBusy() {
		return
	}
	dir := filepath.Clean(a.cfg.Dir())
	config, err := os.UserConfigDir()
	if err != nil {
		a.notify("Couldn't locate PDF page notes for backup")
		return
	}
	notes := filepath.Join(config, "dot", "page-notes")
	flights := activeNotebookWrites(func(p string) bool { return withinBackupRoot(p, dir) || withinBackupRoot(p, notes) })
	plan, err := a.planBackup(dir, notes)
	if err != nil {
		a.notify("Couldn't back up: " + err.Error())
		return
	}
	s.backing = true
	a.async(func() func() {
		n, errs, failure := runBackup(plan, flights, func() (int, error) {
			return stageAndSaveBackup(dir, notes, a.exp.CreateFile)
		})
		return func() {
			s.backing = false
			for i, item := range plan {
				if item.owner.doc == item.doc && errs[i] == nil {
					item.owner.savedUpTo(item.path, nil, "", item.snapshot.Edits)
				}
			}
			if errors.Is(failure, explorer.ErrUserDecline) {
				return
			}
			if failure != nil {
				a.notify("Couldn't back up: " + failure.Error())
			} else {
				a.notify(fmt.Sprintf("Backed up and verified %d %s", n, plural2(n, "file", "files")))
			}
		}
	})
}

func runBackup(plan []backupSave, flights []*notebookWrite, archive func() (int, error)) (int, []error, error) {
	errs := make([]error, len(plan))
	var failure error
	// Run every reservation once, even if one fails; later reservations
	// cannot allow an older encode to overwrite them.
	for i, item := range plan {
		errs[i] = item.save(item.snapshot)
		if errs[i] != nil {
			failure = errs[i]
		}
	}
	for _, flight := range flights {
		<-flight.done
		if flight.err != nil && !errors.Is(flight.err, errSaveSuperseded) {
			failure = flight.err
		}
	}
	if failure != nil {
		return 0, errs, failure
	}
	n, failure := archive()
	return n, errs, failure
}

func stageAndSaveBackup(dir, notes string, pick func(string) (io.WriteCloser, error)) (int, error) {
	files, size, err := backupFiles(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	if notes != "" {
		side, n, err := scanBackupFiles(notes, ".dot-backup/page-notes")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
		if n > maxExpandedBytes-size || len(files)+len(side) > maxArchiveEntries {
			return 0, errors.New("the backup exceeds the local verification size limit")
		}
		files = append(files, side...)
	}
	if len(files) == 0 {
		return 0, errors.New("there are no notebooks yet")
	}
	tmp, err := os.CreateTemp("", "dot-backup-*.zip")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := writeBackup(&limitedBackupWriter{w: tmp, remaining: maxArchiveBytes}, dir, files); err != nil {
		return 0, err
	}
	info, err := tmp.Stat()
	if err != nil {
		return 0, err
	}
	checked, err := verifyBackupZIP(tmp, info.Size())
	if err != nil {
		return 0, err
	}
	if checked != len(files) {
		return 0, errors.New("archive is incomplete")
	}
	for _, file := range files {
		info, err := os.Lstat(file.source)
		if err != nil || !sameBackupFile(info, file.info) {
			return 0, errors.New("a library file changed during backup; quit editing briefly and retry")
		}
	}
	wc, err := pick("dot backup " + time.Now().Format("2006-01-02") + ".zip")
	if err != nil {
		return 0, err
	}
	_, err = io.CopyN(wc, io.NewSectionReader(tmp, 0, info.Size()), info.Size())
	if err = errors.Join(err, wc.Close()); err != nil {
		return 0, err
	}
	return checked, nil
}

type limitedBackupWriter struct {
	w         io.Writer
	remaining int64
}

func (w *limitedBackupWriter) Write(b []byte) (int, error) {
	if int64(len(b)) > w.remaining {
		return 0, errors.New("ZIP exceeds the local verification size limit")
	}
	n, err := w.w.Write(b)
	w.remaining -= int64(n)
	if err == nil && n != len(b) {
		err = io.ErrShortWrite
	}
	return n, err
}

func verifyBackupZIP(r io.ReaderAt, size int64) (int, error) {
	if size <= 0 || size > maxArchiveBytes {
		return 0, errors.New("ZIP is empty or exceeds the local verification size limit")
	}
	bounded := &backupIndexReader{r: r, remaining: 4 << 20, scanning: true}
	z, err := zip.NewReader(bounded, size)
	bounded.scanning = false
	if err != nil {
		return 0, err
	}
	if len(z.File) == 0 || len(z.File) > maxArchiveEntries {
		return 0, errors.New("ZIP has no files or exceeds the local verification entry limit")
	}
	var total uint64
	seen := make(map[string]bool, len(z.File))
	count := 0
	for _, f := range z.File {
		n := strings.TrimSuffix(f.Name, "/")
		if n == "." || !fs.ValidPath(n) || path.IsAbs(n) || strings.ContainsAny(n, "\\:\x00") || seen[n] {
			return 0, errors.New("ZIP contains an unsafe or duplicate path")
		}
		seen[n] = true
		if f.FileInfo().IsDir() {
			continue
		}
		if !f.Mode().IsRegular() {
			return 0, errors.New("ZIP contains a link or unsupported file type")
		}
		if f.UncompressedSize64 > uint64(maxExpandedBytes)-total {
			return 0, errors.New("ZIP exceeds the local expanded-size limit")
		}
		inside, err := f.Open()
		if err != nil {
			return 0, err
		}
		sum := crc32.NewIEEE()
		actual, err := io.Copy(sum, io.LimitReader(inside, int64(f.UncompressedSize64)+1))
		if err = errors.Join(err, inside.Close()); err != nil {
			return 0, err
		}
		if uint64(actual) != f.UncompressedSize64 || sum.Sum32() != f.CRC32 {
			return 0, errors.New("a ZIP entry failed its size or checksum check")
		}
		total += uint64(actual)
		count++
	}
	if count == 0 {
		return 0, errors.New("ZIP contains no files")
	}
	return count, nil
}

// Bound ZIP central-directory reader work and allocation before file-count
// validation. The same reader is unrestricted during the separately capped
// streaming content check.
type backupIndexReader struct {
	r         io.ReaderAt
	remaining int
	scanning  bool
}

func (r *backupIndexReader) ReadAt(p []byte, offset int64) (int, error) {
	if r.scanning {
		if len(p) > r.remaining {
			return 0, errors.New("ZIP directory exceeds the local verification limit")
		}
		r.remaining -= len(p)
	}
	return r.r.ReadAt(p, offset)
}

func verifyPickedBackup(r io.ReadCloser) (int, error) {
	defer r.Close()
	tmp, err := os.CreateTemp("", "dot-verify-*.zip")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.Copy(tmp, io.LimitReader(r, maxArchiveBytes+1))
	if err != nil {
		return 0, err
	}
	return verifyBackupZIP(tmp, n)
}

func (a *App) verifyBackup() {
	s := &a.settingsUI
	if a.backupPickerBusy() {
		return
	}
	s.verifyingBackup = true
	a.async(func() func() {
		reader, err := a.chooseFile("zip")
		n := 0
		if err == nil {
			n, err = verifyPickedBackup(reader)
		}
		return func() {
			s.verifyingBackup = false
			if errors.Is(err, explorer.ErrUserDecline) {
				return
			}
			if err != nil {
				a.notify("Couldn't verify backup: " + err.Error())
			} else {
				a.notify(fmt.Sprintf("ZIP readable: %d %s checked. Nothing restored.", n, plural2(n, "file", "files")))
			}
		}
	})
}

// measureLibrary finds how big the notebook folder is, for Settings.
func (a *App) measureLibrary() {
	if a.results == nil {
		return
	}
	dir := filepath.Clean(a.cfg.Dir())
	a.async(func() func() {
		files, size, err := backupFiles(dir)
		return func() {
			a.settingsUI.library = ""
			if err == nil && len(files) > 0 {
				a.settingsUI.library = fmt.Sprintf("%d %s, %s. ", len(files), plural2(len(files), "file", "files"), bytesLabel(size))
			}
		}
	})
}

func bytesLabel(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	default:
		return fmt.Sprintf("%.0f KB", max(1, float64(n)/1e3))
	}
}
