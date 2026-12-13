//go:build !android && !tabletpreview

package ui

import (
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"image"
	"time"
)

// No dock state, controls or preview resources in the desktop app.
// The phone APK has its own UI package and doesn't import this one.
type penDockState struct{}

func (*App) penDockTyping(C) bool { return false }

func (*App) penDockKey(key.Event) bool        { return false }
func (*App) showPenDockGuide(C)               {}
func (*App) penDockSettingsClicks(C)          {}
func (*App) penDockControls(C) D              { return D{} }
func (*App) penDockView(C)                    {}
func (*App) penDockRailRect() image.Rectangle { return image.Rectangle{} }

func (*App) penDockWorkspace(C) bool                         { return false }
func (*App) penDockMiniBar(C) D                              { return D{} }
func (*App) penDockHideTools(C) D                            { return D{} }
func (*App) penDockFollowStroke(float32, float32, time.Time) {}

func (*App) penDockFollowRows(r []setting) []setting { return r }

func (*App) penDockStyleIntercept() bool { return false }

func (*App) tabletReaderCompact(C) bool   { return false }
func (*App) tabletReaderExtraActions(C) D { return D{} }

func (*App) configurePenDockSplit(*App, bool)               {}
func (*App) penDockInactive() bool                          { return false }
func (a *App) noteSplitPointer(_ pointer.Event, right bool) { a.paneActive = right }
func (*App) settleSplitPenDock(C, *App)                     {}

func (a *App) selectSplitDockTab(right bool) bool { a.paneActive = right; return true }

func (*App) syncPenDockWritingTray() {}
