//go:build tabletpreview && !linux && !(android && dottablet)

package ui

import "os"

func publishSharedPDF(src, dst string) error {
	return os.Link(src, dst)
}
