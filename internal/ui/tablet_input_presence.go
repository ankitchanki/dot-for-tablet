//go:build android || tabletpreview

package ui

import "sync/atomic"

// Keep the bits in sync with app.dot.TabletInputDevices.
const (
	tabletInputKeyboard uint32 = 1 << iota
	tabletInputMouse
)

var tabletInputMask atomic.Uint32

func tabletKeyboardPresent() bool { return tabletInputMask.Load()&tabletInputKeyboard != 0 }
func tabletMousePresent() bool    { return tabletInputMask.Load()&tabletInputMouse != 0 }
