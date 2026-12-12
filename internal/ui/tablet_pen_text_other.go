//go:build !android || !dottablet

package ui

const penTextAvailable = false

func openPenText(bool, func(string)) bool { return false }
