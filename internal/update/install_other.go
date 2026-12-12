//go:build !android

package update

import (
	"context"
	"errors"
)

// Host tests do not invoke the Android package installer.

func CanInstall() bool { return false }

func Download(ctx context.Context, rel Release, progress func(done, total int64)) error {
	return errors.ErrUnsupported
}

func Staged() (string, bool) { return "", false }

func ApplyStaged() bool { return false }

func DownloadSize(rel Release) int64 { return 0 }

// Install is for systems where the user confirms an install (Android).
func Install() error { return errors.ErrUnsupported }
