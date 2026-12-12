//go:build tabletpreview

package ui

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/x/explorer"

	"dot/internal/document"
)

func TestBackupSplitDraftsAndEarlierNotebookWrite(t *testing.T) {
	lib, notes := t.TempDir(), t.TempDir()
	left, right := newKeyApp(t, document.New()).App, newKeyApp(t, document.New()).App
	left.pane, right.backupParent, right.pageNotesParent = right, left, left
	left.path = filepath.Join(lib, "left.xopp")
	right.path = filepath.Join(notes, "source-digest", "page-2.dott")
	typeCloseDraft(t, left, "visible notebook draft")
	typeCloseDraft(t, right, "uncommitted PDF side note")

	olderPath := filepath.Join(lib, "previous.xopp")
	earlier := reserveNotebookSave(olderPath)
	pending := activeNotebookWrites(func(p string) bool { return p == olderPath })
	if len(pending) != 1 {
		t.Fatalf("earlier background save not tracked: %d", len(pending))
	}
	plan, err := right.planBackup(lib, notes) // opened Settings on the right
	if err != nil || len(plan) != 2 {
		t.Fatalf("need both tabs prepared: %d %v", len(plan), err)
	}
	out := filepath.Join(t.TempDir(), "result.zip")
	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, _, err := runBackup(plan, pending, func() (int, error) {
			return stageAndSaveBackup(lib, notes, func(string) (io.WriteCloser, error) { return os.Create(out) })
		})
		done <- result{n, err}
	}()
	select {
	case <-done:
		t.Fatal("archive proceeded before old write finished")
	case <-time.After(40 * time.Millisecond):
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("picker destination created before old write finished")
	}
	if err := earlier(document.New()); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.n != 3 || r.err != nil {
		t.Fatalf("backup creation: %+v", r)
	}
	z, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	expected := map[string]string{"left.xopp": "visible notebook draft", ".dot-backup/page-notes/source-digest/page-2.dott": "uncommitted PDF side note"}
	for _, f := range z.File {
		text, ok := expected[f.Name]
		if !ok {
			continue
		}
		in, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(in)
		in.Close()
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(t.TempDir(), filepath.Base(f.Name))
		if err := os.WriteFile(target, data, 0600); err != nil {
			t.Fatal(err)
		}
		d, err := document.OpenFile(target)
		if err != nil {
			t.Fatal(err)
		}
		items := d.Pages[0].TopLayer().Items
		if len(items) != 1 || items[0].(*document.RawElement).Text() != text {
			t.Fatalf("lost draft from %s", f.Name)
		}
		delete(expected, f.Name)
	}
	if len(expected) != 0 {
		t.Fatalf("missing files: %v", expected)
	}
}

func TestBackupAbortsBeforeArchiveOnFailedSave(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, "file")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	a := newKeyApp(t, document.New()).App
	a.path = filepath.Join(blocked, "bad.xopp")
	typeCloseDraft(t, a, "must not be lost")
	plan, err := a.planBackup(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	called := false
	_, _, err = runBackup(plan, nil, func() (int, error) { called = true; return 0, nil })
	if err == nil || called || !a.doc.Dirty || a.pane != nil {
		t.Fatalf("failed save started archive or dropped document: called=%v error=%v", called, err)
	}
}

func TestBackupFileRaceCancelAndShortDestination(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.xopp")
	if err := os.WriteFile(f, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	list, _, err := backupFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte("updated content"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := writeBackup(&out, dir, list); err == nil {
		t.Fatal("file changed after enumeration was silently archived")
	}
	if _, err := stageAndSaveBackup(dir, "", func(string) (io.WriteCloser, error) { return nil, explorer.ErrUserDecline }); !errors.Is(err, explorer.ErrUserDecline) {
		t.Fatal(err)
	}
	bad := &artificialExportWriter{n: 1}
	if _, err := stageAndSaveBackup(dir, "", func(string) (io.WriteCloser, error) { return bad, nil }); !errors.Is(err, io.ErrShortWrite) || !bad.closed {
		t.Fatalf("short provider write reported success or leaked writer: %v", err)
	}
}

func mkStoredZip(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestBackupVerifyRejectsTraversalAndCorruptionButKeepsLibraryAssets(t *testing.T) {
	for _, key := range []string{"../unsafe.txt", "/absolute.txt", "a\\evil", "C:/evil"} {
		raw := mkStoredZip(t, key, []byte("content"))
		if _, err := verifyBackupZIP(bytes.NewReader(raw), int64(len(raw))); err == nil {
			t.Fatalf("unsafe ZIP name verified: %q", key)
		}
	}
	raw := mkStoredZip(t, "asset.txt", []byte("distinct checksum value"))
	i := bytes.Index(raw, []byte("distinct checksum value"))
	if i < 0 {
		t.Fatal("cannot locate test payload")
	}
	raw[i] ^= 0x40
	if _, err := verifyBackupZIP(bytes.NewReader(raw), int64(len(raw))); err == nil {
		t.Fatal("corrupt payload verified")
	}
	dir := t.TempDir()
	backup := filepath.Join(dir, "dot backup repeated.zip")
	if err := os.WriteFile(filepath.Join(dir, "research.zip"), mkStoredZip(t, "data", []byte("real asset")), 0600); err != nil {
		t.Fatal(err)
	}
	if n, err := stageAndSaveBackup(dir, "", func(string) (io.WriteCloser, error) { return os.Create(backup) }); err != nil || n != 1 {
		t.Fatalf("first backup: %d %v", n, err)
	}
	files, _, err := backupFiles(dir)
	if err != nil || len(files) != 1 || !strings.Contains(files[0].path, "research.zip") {
		t.Fatalf("generated archive recursed or legitimate ZIP excluded: %v %v", files, err)
	}
}
