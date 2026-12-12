//go:build android || tabletpreview

package ui

import (
	"bytes"
	"io"
	"path/filepath"
	"testing"
)

type providerFile struct {
	namedOnly
	left              []byte
	previous, changes int
	final             error
}

func (p *providerFile) URI() string { return "content://provider/test" }

func (p *providerFile) Read(buf []byte) (int, error) {
	if p.previous != len(buf) {
		p.previous = len(buf)
		p.changes++
	}
	n := copy(buf[:min(len(buf), 15791)], p.left)
	p.left = p.left[n:]
	if len(p.left) == 0 {
		return n, p.final
	}
	return n, nil
}

func TestTabletPickedStream(t *testing.T) {
	contents := bytes.Repeat([]byte("sample PDF contents"), 36000)
	src := &providerFile{namedOnly: namedOnly{filepath.Join(t.TempDir(), "test.pdf")}, left: contents, final: io.EOF}
	if pickedPath(src) != "" || pickedName(src, "") != "test.pdf" {
		t.Fatal("a provider name must not be treated as a local path")
	}
	got, err := readPickedFile(src)
	if err != nil || !bytes.Equal(got, contents) || src.changes != 1 {
		t.Fatalf("read %d bytes, err=%v, requested %d different buffers", len(got), err, src.changes)
	}
	src.left, src.final = contents, io.ErrUnexpectedEOF
	if got, err = readPickedFile(src); err != io.ErrUnexpectedEOF || got != nil {
		t.Fatal("partial files must not be kept")
	}
}

func TestTabletPickedStreamNoProgress(t *testing.T) {
	src := &providerFile{}
	if got, err := readPickedFile(src); err != io.ErrNoProgress || got != nil {
		t.Fatalf("stalled provider: got %v, %v", got, err)
	}
}
