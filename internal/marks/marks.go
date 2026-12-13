// Package marks keeps what people add to their notebooks on Home: pins and
// tags. They live in one file beside the settings (never inside the
// notebooks), by each notebook's path.
package marks

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Limits that keep cards tidy.
const (
	MaxTags = 8  // on a notebook
	maxLen  = 24 // characters in a tag
)

// PDFView remembers where the reader left a PDF notebook. Offsets are
// document points, not device pixels. Zero zoom means automatic page fit.
type PDFView struct {
	Zoom, X, Y float32
	Page       int `json:",omitempty"` // one-based page; zero omits the first page
}

// PDFMargin controls the adjacent writable page-note column. Width is
// the right pane's percent of the workspace; zero means its default.
type PDFMargin struct {
	Enabled bool `json:",omitempty"`
	Width   int  `json:",omitempty"`
}

// Mark is private local metadata, not part of the exported notebook.
type Mark struct {
	Folder      FolderStyle `json:",omitzero"`
	FolderMoves []string    `json:",omitempty"`
	Pinned      bool        `json:",omitempty"`
	Tags        []string    `json:",omitempty"`
	View        PDFView     `json:",omitzero"`
	Margin      PDFMargin   `json:",omitzero"`
	StudyMoves  []string    `json:",omitempty"`
	SourceKind  string      `json:",omitempty"`
}

func (m Mark) empty() bool {
	return !m.Pinned && len(m.Tags) == 0 && m.View == (PDFView{}) &&
		m.Margin == (PDFMargin{}) && len(m.StudyMoves) == 0 && m.SourceKind == "" && m.Folder == (FolderStyle{}) && len(m.FolderMoves) == 0
}

// Has reports whether the notebook has tag (in any case).
func (m Mark) Has(tag string) bool {
	return slices.ContainsFunc(m.Tags, func(t string) bool { return strings.EqualFold(t, tag) })
}

var (
	mu  sync.Mutex
	all = map[string]Mark{}
)

func file() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dot", "marks.json"), nil
}

func read() (map[string]Mark, error) {
	out := map[string]Mark{}
	p, err := file()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out == nil { // the file says null
		out = map[string]Mark{}
	}
	return out, nil
}

// Load reads the marks again: another window may have changed them.
func Load() error {
	mu.Lock()
	defer mu.Unlock()
	m, err := read()
	if err == nil {
		all = m
	}
	return err
}

// Of is the mark of the notebook at path.
func Of(path string) Mark {
	mu.Lock()
	defer mu.Unlock()
	return all[filepath.Clean(path)]
}

// change edits the marks as they now are on disk, and saves them. A file
// that can't be read is left alone rather than overwritten.
func change(f func(m map[string]Mark)) error {
	mu.Lock()
	defer mu.Unlock()
	m, err := read()
	if err != nil {
		return err
	}
	f(m)
	p, err := file()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "marks-*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	all = m
	return nil
}

func put(m map[string]Mark, path string, k Mark) {
	if k.empty() {
		delete(m, path)
	} else {
		m[path] = k
	}
}

// SetPDFView updates only reading state, preserving pins and tags.
func SetPDFView(path string, v PDFView) error {
	path = filepath.Clean(path)
	return change(func(m map[string]Mark) {
		k := m[path]
		k.View = v
		put(m, path, k)
	})
}

// SetPDFMargin changes only the page-note layout. Pin, tags, reading
// position and zoom remain untouched.
func SetPDFMargin(path string, value PDFMargin) error {
	path = filepath.Clean(path)
	return change(func(m map[string]Mark) {
		k := m[path]
		k.Margin = value
		put(m, path, k)
	})
}

// Pin pins the notebook at path, or unpins it.
func Pin(path string, on bool) error {
	path = filepath.Clean(path)
	return change(func(m map[string]Mark) {
		k := m[path]
		k.Pinned = on
		put(m, path, k)
	})
}

// AddTags gives the notebook at path the tags written in s, separated by
// spaces or commas, as many as there's room for.
func AddTags(path, s string) error {
	path = filepath.Clean(path)
	return change(func(m map[string]Mark) {
		k := m[path]
		k.Tags = slices.Clone(k.Tags)
		for _, t := range Parse(s) {
			if len(k.Tags) < MaxTags && !k.Has(t) {
				k.Tags = append(k.Tags, t)
			}
		}
		put(m, path, k)
	})
}

// RemoveTag takes tag off the notebook at path.
func RemoveTag(path, tag string) error {
	path = filepath.Clean(path)
	return change(func(m map[string]Mark) {
		k := m[path]
		k.Tags = slices.DeleteFunc(slices.Clone(k.Tags), func(t string) bool { return strings.EqualFold(t, tag) })
		put(m, path, k)
	})
}

// SetSourceKind labels a converted original without making its copy editable on disk.
func SetSourceKind(path, kind string) error {
	if kind != "MD" && kind != "TXT" && kind != "EPUB" && kind != "DOCX" {
		return nil
	}
	path = filepath.Clean(path)
	return change(func(m map[string]Mark) {
		k := m[path]
		k.SourceKind = kind
		put(m, path, k)
	})
}

// Rename keeps a notebook's mark when its file gets a new path.
func Rename(old, path string) error {
	old, path = filepath.Clean(old), filepath.Clean(path)
	return change(func(m map[string]Mark) {
		if old == path {
			return
		}
		src, dst := m[old], m[path]
		// Paths can be reused. Keep rename hints with the original path;
		// reading state and user marks follow the renamed file.
		dst.Pinned, dst.Tags, dst.View, dst.Margin = src.Pinned, src.Tags, src.View, src.Margin
		src.Pinned, src.Tags, src.View, src.Margin = false, nil, PDFView{}, PDFMargin{}
		dst.SourceKind, src.SourceKind = src.SourceKind, ""
		put(m, old, src)
		put(m, path, dst)
		addStudyMove(m, old, path)
	})
}

// Parse reads the tags in s: "#Exam, unit-2" is exam and unit-2. Tags are
// letters, digits, - and _, in lower case.
func Parse(s string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == '#' }) {
		t := []rune(strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
				return r
			}
			return -1
		}, f))
		if len(t) > maxLen {
			t = t[:maxLen]
		}
		if tag := string(t); tag != "" && !slices.Contains(out, tag) {
			out = append(out, tag)
		}
	}
	return out
}

// Match reports whether a notebook called name, marked m, is found by query.
// Its name has the query in it, or each word of the query is in its name or
// a tag; a word with # only looks at tags: that very tag if known says it's
// one, and otherwise any that starts with it.
func Match(name string, m Mark, query string, known func(tag string) bool) bool {
	name, query = strings.ToLower(name), strings.ToLower(strings.TrimSpace(query))
	if strings.Contains(name, query) {
		return true
	}
	for _, w := range strings.Fields(query) {
		tag, only := strings.CutPrefix(w, "#")
		exact := only && known != nil && known(tag)
		if !only && strings.Contains(name, w) {
			continue
		}
		if !slices.ContainsFunc(m.Tags, func(t string) bool {
			t = strings.ToLower(t)
			switch {
			case exact:
				return t == tag
			case only:
				return strings.HasPrefix(t, tag)
			}
			return strings.Contains(t, w)
		}) {
			return false
		}
	}
	return true
}
