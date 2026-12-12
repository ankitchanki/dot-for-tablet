package document

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	MaxChapters     = 512
	MaxChapterTitle = 120
	maxChapterBytes = 1 << 20
)

// Chapter is local to a notebook. A deleted page is intentionally an
// unresolved link, not a link to whichever page now has its old index.
type Chapter struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Source string `json:"source"`
	Parent string `json:"parent,omitempty"`
}

func NewChapterID() string {
	var b [12]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (c Chapter) valid() bool {
	return len(c.ID) > 0 && len(c.ID) <= 64 && utf8.ValidString(c.Title) &&
		strings.TrimSpace(c.Title) != "" && !strings.ContainsAny(c.Title, "\r\n") &&
		utf8.RuneCountInString(c.Title) <= MaxChapterTitle &&
		IsPageLink(c.Source) && len(c.Source) > len(pageLink) && len(c.Source) <= 128 &&
		len(c.Parent) <= 64 && c.Parent != c.ID
}

func validateChapters(items []Chapter) bool {
	if len(items) > MaxChapters {
		return false
	}
	index := make(map[string]Chapter, len(items))
	for _, c := range items {
		if _, exists := index[c.ID]; exists || !c.valid() {
			return false
		}
		index[c.ID] = c
	}
	for _, c := range items {
		if c.Parent == "" {
			continue
		}
		parent, exists := index[c.Parent]
		if !exists || parent.Parent != "" {
			return false
		}
	}
	return true
}

func decodeChapters(r io.Reader) []Chapter {
	d := json.NewDecoder(r)
	if tok, err := d.Token(); err != nil || tok != json.Delim('[') {
		return nil
	}
	var result []Chapter
	for d.More() {
		var c Chapter
		if len(result) >= MaxChapters || d.Decode(&c) != nil {
			return nil
		}
		result = append(result, c)
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim(']') {
		return nil
	}
	if _, err := d.Token(); err != io.EOF || !validateChapters(result) {
		return nil
	}
	return result
}

type chapterEdit struct{ before, after []Chapter }

func (e chapterEdit) Apply(d *Document)  { d.Chapters = e.after }
func (e chapterEdit) Revert(d *Document) { d.Chapters = e.before }

// EditChapter adds or replaces an item by identifier; releasing a root
// promotes its children rather than deleting unrelated authored bookmarks.
func (d *Document) EditChapter(h *History, c Chapter, remove bool) error {
	next := append([]Chapter(nil), d.Chapters...)
	for i, old := range d.Chapters {
		if old.ID != c.ID {
			continue
		}
		if remove {
			next = append(next[:i], next[i+1:]...)
			for j := range next {
				if next[j].Parent == c.ID {
					next[j].Parent = ""
				}
			}
		} else {
			next[i] = c
		}
		if !validateChapters(next) {
			return errors.New("invalid chapter")
		}
		h.Do(d, chapterEdit{d.Chapters, next})
		return nil
	}
	if remove {
		return errors.New("chapter is no longer present")
	}
	next = append(next, c)
	if !validateChapters(next) {
		return errors.New("invalid chapter or chapter limit reached")
	}
	h.Do(d, chapterEdit{d.Chapters, next})
	return nil
}
