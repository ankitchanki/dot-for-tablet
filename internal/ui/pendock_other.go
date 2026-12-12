//go:build !android && !tabletpreview

package ui

import "gioui.org/io/key"

// No dock state, controls or preview resources in the desktop app.
// The phone APK has its own UI package and doesn't import this one.
type penDockState struct{}

func (*App) penDockKey(key.Event) bool { return false }
func (*App) showPenDockGuide(C)        {}
func (*App) penDockSettingsClicks(C)   {}
func (*App) penDockControls(C) D       { return D{} }
func (*App) penDockView(C)             {}
