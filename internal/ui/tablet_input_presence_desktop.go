//go:build !android && !tabletpreview

package ui

func tabletKeyboardPresent() bool { return true }
func tabletMousePresent() bool    { return true }
