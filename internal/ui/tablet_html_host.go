//go:build !android && tabletpreview

package ui

import "errors"

func presentStyledHTML(_ string) error {
	return errors.New("formatted HTML reader requires Android WebView")
}
