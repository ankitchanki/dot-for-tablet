//go:build (!android || !dottablet) && !tabletpreview

package ui

import (
	"gioui.org/io/key"
	"image"
)

type tabletReaderChrome struct {
	titlePageCount        bool
	display, layer, pages image.Rectangle
}

func (*App) readerLayersOpen() bool              { return false }
func (*App) closeReaderLayers()                  {}
func (*App) readerLayerKey(C, key.Event) bool    { return false }
func (*App) readerLayersMenuEntry(C) D           { return D{} }
func (*App) readerLayersView(C, image.Rectangle) {}
