//go:build (android && dottablet) || (linux && tabletpreview)

package ui

func libraryFolderMove(src, dst string) error { return moveTabletNoReplace(src, dst) }
