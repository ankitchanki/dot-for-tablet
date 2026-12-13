//go:build !android || !dottablet || !tabletvault

package ui

const tabletPrivateNoteEnabled = false

func openTabletPrivateNote() bool { return false }

func tabletPrivateNoteAvailable() bool { return false }
