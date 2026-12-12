// Package trash moves deleted notebooks to the app's private Trash.
package trash

// Move puts path in the Trash.
func Move(path string) error { return move(path) }
