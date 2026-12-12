//go:build !android && !tabletpreview

package ui

type tabletBarState struct{}

func (*App) toolbarSettingsClicks(C)   {}
func (*App) toolbarRows() []setting    { return nil }
func (*App) tabletNotebookBars(C) bool { return false }
