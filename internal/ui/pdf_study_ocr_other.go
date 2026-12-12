//go:build (!android && !tabletpreview) || (android && !tabletocr)

package ui

import (
	"context"
	"errors"
	"image"
)

func studyOCRAvailable() bool { return false }

func runStudyOCR(context.Context, image.Image, string) (string, error) {
	return "", errors.New("Local OCR is unavailable in this build.")
}
