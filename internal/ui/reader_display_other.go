//go:build (!android || !dottablet) && !tabletpreview

package ui

import "image"

type readerDisplayState struct{}

func (*App) readerDisplayMenuEntry(C) D           { return D{} }
func (*App) readerDisplayButton(C) D              { return D{} }
func (*App) readerDisplayView(C, image.Rectangle) {}
func (*App) readerDisplayOpen() bool              { return false }
func (*App) closeReaderDisplay()                  {}
