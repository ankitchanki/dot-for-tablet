//go:build (!android || !dottablet) && !tabletpreview

package ui

import (
	"gioui.org/io/key"
	"image"
)

type tabletRadial struct{}

func (*App) tabletRadialSetBounds(image.Rectangle) {}
func (*App) tabletRadialSetInset(image.Point)      {}
func (*App) tabletRadialClearBounds()              {}
func (*App) tabletRadialView(C)                    {}
func (*App) tabletRadialTyping(C) bool             { return false }
func (*App) tabletRadialKey(C, key.Event) bool     { return false }
func (*App) tabletRadialOpen() bool                { return false }
func (*App) tabletRadialClose()                    {}
