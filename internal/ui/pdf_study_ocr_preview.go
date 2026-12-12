//go:build !android && tabletpreview

package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
)

func studyOCRAvailable() bool {
	if os.Getenv("DOT_OCR_PREVIEW") != "1" {
		return false
	}
	_, err := exec.LookPath("tesseract")
	return err == nil
}

func runStudyOCR(ctx context.Context, img image.Image, _ string) (string, error) {
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "tesseract", "stdin", "stdout", "-l", "hin+eng", "--psm", "3")
	cmd.Stdin = buf
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", errors.New("Local Tesseract failed. The preview needs both Hindi and English models.")
	}
	return string(out), nil
}
