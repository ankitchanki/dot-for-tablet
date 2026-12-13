//go:build !android || !dottablet

package ui

import "errors"

func readerShareDirectory() (string, error) {
	return "", errors.New("Android Share is available only on Android tablets")
}
func openReaderSharesheet(string, string) error {
	return errors.New("Android Sharesheet is not available")
}
