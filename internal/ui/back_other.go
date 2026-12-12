//go:build !android

package ui

import "gioui.org/app"

type windowBack struct{}

func (*windowBack) attach(app.ViewEvent) {}
func (*windowBack) frame(*App)           {}
func (*windowBack) sync(*App)            {}
