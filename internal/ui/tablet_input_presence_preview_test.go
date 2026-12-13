//go:build tabletpreview

package ui

import "testing"

func setTabletInputPresenceForTest(keyboard, mouse bool) func() {
	var mask uint32
	if keyboard {
		mask |= tabletInputKeyboard
	}
	if mouse {
		mask |= tabletInputMouse
	}
	before := tabletInputMask.Swap(mask)
	return func() { tabletInputMask.Store(before) }
}

func TestTabletInputPresenceIndependentCapabilities(t *testing.T) {
	for _, tc := range []struct{ keyboard, mouse bool }{
		{false, false}, {true, false}, {false, true}, {true, true},
	} {
		restore := setTabletInputPresenceForTest(tc.keyboard, tc.mouse)
		if got := tabletKeyboardPresent(); got != tc.keyboard {
			t.Errorf("keyboard=%v, want %v", got, tc.keyboard)
		}
		if got := tabletMousePresent(); got != tc.mouse {
			t.Errorf("mouse=%v, want %v", got, tc.mouse)
		}
		restore()
	}
}
