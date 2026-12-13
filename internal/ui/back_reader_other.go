//go:build !android && !tabletpreview

package ui

type readerBackPreviewState struct{}

func (*App) drawReaderBackPreview(C) bool { return false }
func (*App) readerBackDrawing() bool      { return false }
