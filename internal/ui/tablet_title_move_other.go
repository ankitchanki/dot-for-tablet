//go:build tabletpreview && !linux && !(android && dottablet)

package ui

import (
	"errors"
	"os"
)

func moveTabletNoReplace(src, dst string) error {
	if err := os.Link(src, dst); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		return errors.Join(err, os.Remove(dst))
	}
	return nil
}
