//go:build (!android || !dottablet) && !tabletpreview

package ui

func (*App) pollTabletOpen() {}
