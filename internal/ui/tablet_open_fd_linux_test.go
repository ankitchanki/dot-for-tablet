//go:build tabletpreview && linux

package ui

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestTabletOpenWithPipeTimeout(t *testing.T) {
	var fds [2]int
	if err := syscall.Pipe(fds[:]); err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fds[1])
	f, err := sharedDescriptor(fds[0], 50*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	done := make(chan error, 1)
	go func() { _, err := f.Read(make([]byte, 1)); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("pipe: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("provider stalled import queue")
	}
}

func TestTabletOpenWithDescriptorType(t *testing.T) {
	dir := t.TempDir()
	fd, err := syscall.Open(dir, syscall.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sharedDescriptor(fd, time.Minute); err == nil {
		t.Fatal("accepted directory")
	}
	fd, err = syscall.Open(filepath.Join(dir, "test"), syscall.O_CREAT|syscall.O_RDONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	f, err := sharedDescriptor(fd, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFL, 0)
	if errno != 0 || flags&syscall.O_NONBLOCK != 0 {
		t.Fatal("changed regular-file flags")
	}
}
