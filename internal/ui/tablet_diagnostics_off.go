//go:build !tabletdebug || (!android && !tabletpreview)

package ui

import (
	"image"
	"time"
)

// These empty methods inline away. No recorder, controls or device data
// are present in ordinary release builds.
type diagnosticState struct{}

func (*App) diagnosticClicks(C)                                                      {}
func (*App) diagnosticRows(rows []setting) []setting                                 { return rows }
func diagnosticFrameMark() time.Time                                                 { return time.Time{} }
func (*App) diagnosticFrame(time.Time, time.Time, time.Time, time.Time, image.Point) {}
func diagnosticNotice(string)                                                        {}

func diagnosticHomeSave(time.Time, bool) {}

func beginTabletLaunchDiagnostics()                   {}
func (*App) diagnosticSettingsReset()                 {}
func (*App) diagnosticSettingsGroup(string, int, int) {}

func diagnosticPenDockEvent(string, bool) {}
func (*App) diagnosticPenDockReset()      {}
func (*App) diagnosticPenDockDraw(bool)   {}
