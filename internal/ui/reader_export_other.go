//go:build (!android || !dottablet) && !tabletpreview

package ui

const readerMenuV2 = false

type readerExportState struct{}

func (*App) readerMenuV2Active() bool      { return false }
func (*App) readerExportOpen() bool        { return false }
func (*App) readerCloseExportChooser()     {}
func (*App) readerHeaderAvailable() bool   { return false }
func (*App) readerSetHeaderAvailable(bool) {}
func (*App) readerMenuClicks(C)            {}
func (*App) readerSearchControl(C, bool) D { return D{} }
func (*App) readerThemeControl(C, bool) D  { return D{} }
func (*App) readerExportEntry(C) D         { return D{} }
func (*App) readerExportChooser(C) D       { return D{} }
