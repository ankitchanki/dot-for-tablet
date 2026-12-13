//go:build (!android || !dottablet) && !tabletpreview

package ui

import "gioui.org/layout"

type tabletTitleState struct{}

func (*App) tabletTitle(C) D                        { return D{} }
func (*App) tabletTitleDialog(C)                    {}
func (*App) tabletTitleFallback(bool) layout.Widget { return func(C) D { return D{} } }

func (*App) tabletRenameOpen() bool { return false }
func (*App) tabletRenameClose()     {}

func (*App) drainTabletHTMLRenames() {}
