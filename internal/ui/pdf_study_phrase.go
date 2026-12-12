package ui

import (
	"errors"
	"strings"
	"unicode"

	"dot/internal/document"
	"dot/internal/pdf"
	"gioui.org/f32"
)

type studyPhrase struct {
	box  document.Rect
	text string
}

func phraseSpans(raw []rune, phrase string, limit int) [][2]int {
	folded, idx := make([]rune, 0, len(raw)), make([]int, 0, len(raw))
	for i, r := range raw {
		if r == 0 || unicode.IsSpace(r) {
			if len(folded) == 0 || folded[len(folded)-1] == ' ' {
				continue
			}
			r = ' '
		}
		folded, idx = append(folded, unicode.ToLower(r)), append(idx, i)
	}
	q := []rune(strings.ToLower(strings.Join(strings.Fields(phrase), " ")))
	if len(q) == 0 {
		return nil
	}
	var out [][2]int
	for i := 0; i+len(q) <= len(folded); i++ {
		j := 0
		for j < len(q) && folded[i+j] == q[j] {
			j++
		}
		if j != len(q) {
			continue
		}
		// Do not link “park” inside “parking”. Preserve partial punctuation.
		word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) }
		if i > 0 && word(q[0]) && word(folded[i-1]) || i+j < len(folded) && word(q[j-1]) && word(folded[i+j]) {
			continue
		}
		out = append(out, [2]int{idx[i], idx[i+j-1] - idx[i] + 1})
		if len(out) >= limit {
			break
		}
		i += j - 1
	}
	return out
}

func lookupStudyPhrase(path string, page int, w, h float32, phrase string, occurrence int) (studyPhrase, error) {
	raw, err := pdf.PageText(path, page)
	if err != nil {
		return studyPhrase{}, errors.New("PDF text could not be read. Try again or use a marker.")
	}
	if len(raw) == 0 {
		return studyPhrase{}, errors.New("No readable text on this page. Use a marker instead.")
	}
	spans := phraseSpans(raw, phrase, 100)
	if len(spans) == 0 {
		return studyPhrase{}, errors.New("Phrase not found on this page.")
	}
	if occurrence <= 0 {
		if len(spans) != 1 {
			return studyPhrase{}, errors.New("More than one match. Enter which occurrence (1 = first).")
		}
		occurrence = 1
	}
	if occurrence > len(spans) {
		return studyPhrase{}, errors.New("That occurrence isn't on this page.")
	}
	span := spans[occurrence-1]
	boxes, sz, err := pdf.TextRects(path, page, [][2]int{span})
	if err != nil || len(boxes) != 1 || len(boxes[0]) == 0 || sz[0] <= 0 || sz[1] <= 0 {
		return studyPhrase{}, errors.New("Couldn't find the phrase's position.")
	}
	kx, ky := w/sz[0], h/sz[1]
	first := boxes[0][0]
	return studyPhrase{
		box:  document.Rect{Min: f32.Pt(first[0]*kx, first[1]*ky), Max: f32.Pt(first[2]*kx, first[3]*ky)},
		text: strings.Join(strings.Fields(string(raw[span[0]:span[0]+span[1]])), " "),
	}, nil
}

func studyBox(b document.Rect) [4]float32 { return [4]float32{b.Min.X, b.Min.Y, b.Max.X, b.Max.Y} }
