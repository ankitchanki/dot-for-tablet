//go:build (android && dottablet) || (linux && tabletpreview)

package ui

import (
	"os"
	"syscall"
	"time"
)

// Only provider pipes/sockets need nonblocking mode. Set it before NewFile
// so Go registers a pollable descriptor. Never alter regular-file flags.
func sharedDescriptor(fd int, timeout time.Duration) (*os.File, error) {
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	switch st.Mode & syscall.S_IFMT {
	case syscall.S_IFREG:
		return os.NewFile(uintptr(fd), "shared document"), nil
	case syscall.S_IFIFO, syscall.S_IFSOCK:
		if err := syscall.SetNonblock(fd, true); err != nil {
			syscall.Close(fd)
			return nil, err
		}
		f := os.NewFile(uintptr(fd), "shared document")
		if err := f.SetReadDeadline(time.Now().Add(timeout)); err != nil {
			f.Close()
			return nil, err
		}
		return f, nil
	default:
		syscall.Close(fd)
		return nil, syscall.EINVAL
	}
}
