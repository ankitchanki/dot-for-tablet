//go:build (android && dottablet) || (linux && tabletpreview)

package ui

import "golang.org/x/sys/unix"

// Android SELinux can deny hard links even inside the app's own
// data directory. A same-directory no-replace rename publishes a
// complete file atomically without the hard-link permission.
func publishSharedPDF(src, dst string) error {
	return unix.Renameat2(unix.AT_FDCWD, src, unix.AT_FDCWD, dst, unix.RENAME_NOREPLACE)
}
