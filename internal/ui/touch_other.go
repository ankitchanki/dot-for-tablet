//go:build !android && !tabletpreview

package ui

import "io"

// The desktop Open command never imports tablet notes.
func (*App) importTextNote(io.Reader, string, string, string) func() { return nil }

// touchUI is off on desktops.
const touchUI = false

// defaultUIScale is the interface size until one is chosen, in %.
const defaultUIScale = 100

// interfaceSizes are the sizes Settings offers, in %.
var interfaceSizes = [3]int{90, 100, 115}

func isStyledHTMLPath(string) bool         { return false }
func (*App) openStyledHTML(string, func()) {}
