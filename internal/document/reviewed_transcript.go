package document

import "strings"

const ReviewedTranscriptLimit = 1600

func CleanReviewedTranscript(text string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(text) {
		if n >= ReviewedTranscriptLimit {
			break
		}
		if r < 32 && r != '\n' && r != '\t' {
			continue
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// SetReviewedTranscript stores an explicit user's transcription, not inferred handwriting.
func (d *Document) SetReviewedTranscript(p *Page, text string) {
	text = CleanReviewedTranscript(text)
	if p != nil && p.ReviewedTranscript != text {
		p.ReviewedTranscript = text
		d.Dirty = true
		d.Edits++
	}
}
