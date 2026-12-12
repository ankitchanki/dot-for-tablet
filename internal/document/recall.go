package document

import (
	"math"
	"strings"
	"unicode/utf8"
)

// RecallCard is study content authored by the reader. Source points into
// this notebook by stable page ID; coordinates are in unzoomed page points.
type RecallCard struct {
	Prompt string `json:"prompt"`
	Answer string `json:"answer"`
	Source string `json:"source"`
	X, Y   float32
}

const (
	MaxRecallCards  = 512
	MaxRecallPrompt = 180
	MaxRecallAnswer = 500
)

// Valid reflects file and editor limits. A missing source page is allowed:
// deleting a page must not silently delete the reader's answer with it.
func (c RecallCard) Valid() bool {
	sane := func(v float32) bool {
		return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) && v >= 0 && v <= 1e7
	}
	nonempty := func(s string, limit int) bool {
		return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= limit
	}
	return nonempty(c.Prompt, MaxRecallPrompt) && nonempty(c.Answer, MaxRecallAnswer) &&
		IsPageLink(c.Source) && len(c.Source) > len(pageLink) && len(c.Source) <= 128 &&
		sane(c.X) && sane(c.Y)
}

// RecallEdit is undoable alongside writing. Index is the location of the
// inserted or removed card at the moment the command was issued.
type RecallEdit struct {
	Card   RecallCard
	Index  int
	Delete bool
}

func (e RecallEdit) Apply(d *Document)  { e.change(d, e.Delete) }
func (e RecallEdit) Revert(d *Document) { e.change(d, !e.Delete) }

func (e RecallEdit) change(d *Document, remove bool) {
	if remove {
		if e.Index < 0 || e.Index >= len(d.RecallCards) || d.RecallCards[e.Index] != e.Card {
			return
		}
		copy(d.RecallCards[e.Index:], d.RecallCards[e.Index+1:])
		d.RecallCards[len(d.RecallCards)-1] = RecallCard{}
		d.RecallCards = d.RecallCards[:len(d.RecallCards)-1]
		return
	}
	if e.Index < 0 || e.Index > len(d.RecallCards) || len(d.RecallCards) >= MaxRecallCards || !e.Card.Valid() {
		return
	}
	d.RecallCards = append(d.RecallCards, RecallCard{})
	copy(d.RecallCards[e.Index+1:], d.RecallCards[e.Index:])
	d.RecallCards[e.Index] = e.Card
}
