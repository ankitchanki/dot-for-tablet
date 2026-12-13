//go:build (!android || !dottablet) && (!linux || !tabletpreview)

package ui

import "errors"

func libraryFolderMove(_, _ string) error { return errors.New("safe directory rename is unavailable") }
