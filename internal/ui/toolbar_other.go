//go:build !android && !tabletpreview

package ui

import "gioui.org/layout"

type tabletBarState struct{}

func (*App) toolbarSettingsClicks(C)   {}
func (*App) toolbarRows() []setting    { return nil }
func (*App) tabletNotebookBars(C) bool { return false }

func (*App) tabletPDFMargins(C) {}

func (a *App) tabletToolStrip(gtx C, axis layout.Axis) D { return a.dockOn(gtx, axis) }
