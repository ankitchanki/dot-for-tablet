package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestWriteAtomicKeepsSiblingAndConcurrentWritersIndependent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.dott")
	sibling := path + ".tmp"
	if err := os.WriteFile(sibling, []byte("existing sibling"), 0600); err != nil {
		t.Fatal(err)
	}
	const n = 8
	start, done := make(chan struct{}), make(chan error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			done <- writeAtomic(path, bytes.Repeat([]byte{byte(i + 1)}, 65536))
		}()
	}
	close(start)
	wg.Wait()
	close(done)
	for err := range done {
		if err != nil {
			t.Fatalf("concurrent writer: %v", err)
		}
	}
	if got, err := os.ReadFile(sibling); err != nil || string(got) != "existing sibling" {
		t.Fatalf("unrelated sibling was modified: %q, %v", got, err)
	}
	if got, err := os.ReadFile(path); err != nil || len(got) != 65536 || got[0] == 0 || got[0] > n ||
		!bytes.Equal(got, bytes.Repeat(got[:1], len(got))) {
		t.Fatal("the target is not a whole write")
	}
	// Force a rename error and verify neither path leaks staging files.
	if err := writeAtomic(dir, []byte("not a directory")); err == nil {
		t.Fatal("expected replacement of the directory to fail")
	}
	for _, d := range []string{dir, filepath.Dir(dir)} {
		if matches, err := filepath.Glob(filepath.Join(d, ".dot-write-*")); err != nil || len(matches) != 0 {
			t.Fatalf("staging files leaked in %s: %v, %v", d, matches, err)
		}
	}
}
