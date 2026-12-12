//go:build !android

package ui

// openExternal opens target on Android; elsewhere it does nothing.
func openExternal(target string) {}
