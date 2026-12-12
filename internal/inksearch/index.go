package inksearch

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"dot/internal/document"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const (
	maxEntries    = 128
	maxTranscript = 1600
	maxQuery      = 160
)

var (
	ErrText     = errors.New("enter a short reviewed transcript for the indexed region")
	ErrCapacity = errors.New("the handwritten search index is full")
	ErrChanged  = errors.New("the selected handwriting has changed, index it again")
)

// Match points to the original ink, not a replacement text object. PageID is
// the notebook's stable page ID supplied by the caller.
type Match struct {
	PageID      string
	Region      document.Rect
	Text        string
	Model       Model
	fingerprint [32]byte
	key         string
}

// Index stores only reviewed text in memory for one open notebook. One UI owner should use it (not
// concurrent-safe). No disk writes, background crawls or model downloads.
type Index struct{ rows []Match }

func (s *Index) Put(ctx context.Context, p *document.Page, result Selection, model Model, reviewed string) error {
	if len(reviewed) > maxTranscript*utf8.UTFMax {
		return ErrText
	}
	reviewed = strings.TrimSpace(reviewed)
	if p == nil || p.ID == "" || !model.Valid() || reviewed == "" || !utf8.ValidString(reviewed) || utf8.RuneCountInString(reviewed) > maxTranscript {
		return ErrText
	}
	key := searchKey(reviewed)
	if key == "" {
		return ErrText
	}
	current, err := collect(ctx, p, result.Region, false)
	if err != nil {
		return err
	}
	if current.Fingerprint != result.Fingerprint {
		return ErrChanged
	}
	row := Match{PageID: p.ID, Region: result.Region, Text: reviewed, Model: model, fingerprint: result.Fingerprint, key: key}
	for i, m := range s.rows {
		if m.PageID == row.PageID && m.Region == row.Region {
			s.rows[i] = row
			return nil
		}
	}
	if len(s.rows) >= maxEntries {
		return ErrCapacity
	}
	s.rows = append(s.rows, row)
	return nil
}

// Search matches normalized phrases and returns bounded snapshot results.
func (s *Index) Search(query string) []Match {
	if len(query) > maxQuery*utf8.UTFMax || !utf8.ValidString(query) || utf8.RuneCountInString(query) > maxQuery {
		return nil
	}
	q := searchKey(query)
	if q == "" {
		return nil
	}
	var hits []Match
	for _, row := range s.rows {
		if strings.Contains(row.key, q) {
			hits = append(hits, row)
		}
	}
	return hits
}

// Current verifies the selection fingerprint before navigating to a match. A
// modification, deletion, hidden layer or invalid anchor cannot open as valid.
func (m Match) Current(ctx context.Context, p *document.Page) bool {
	if p == nil || m.PageID == "" || p.ID != m.PageID {
		return false
	}
	current, err := collect(ctx, p, m.Region, false)
	return err == nil && current.Fingerprint == m.fingerprint
}

func (s *Index) Clear() { s.rows = nil }

func searchKey(s string) string {
	s = norm.NFKC.String(s)
	s = cases.Fold().String(s)
	s = strings.Map(func(r rune) rune {
		// Formatting marks can differ between local recognition and keyboards.
		if r == '\u200c' || r == '\u200d' || r == '\ufeff' {
			return -1
		}
		if unicode.IsPunct(r) || unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(norm.NFKC.String(s)), " ")
}
