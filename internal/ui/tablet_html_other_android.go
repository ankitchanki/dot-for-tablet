//go:build android && !dottablet

package ui

import "io"

func isStyledHTMLPath(string) bool                             { return false }
func (*App) openStyledHTML(string, func())                     {}
func (*App) importStyledHTML(io.Reader, string, string) func() { return nil }
