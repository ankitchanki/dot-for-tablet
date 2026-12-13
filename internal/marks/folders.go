package marks

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// FolderStyle is local Library organization; it is not embedded in documents.
type FolderStyle struct {
	Kind   string `json:",omitempty"`
	Color  int    `json:",omitempty"`
	Icon   int    `json:",omitempty"`
	Symbol string `json:",omitempty"`
	Tags   string `json:",omitempty"`
}

func cleanFolderStyle(value FolderStyle) FolderStyle {
	if value.Kind != "book" && value.Kind != "category" {
		value.Kind = ""
	}
	value.Color = min(5, max(0, value.Color))
	value.Icon = min(4, max(0, value.Icon))
	value.Symbol = strings.TrimSpace(value.Symbol)
	r := []rune(value.Symbol)
	if len(r) > 5 || slices.ContainsFunc(r, func(r rune) bool {
		return unicode.IsControl(r) || unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) && r != '\u200d'
	}) {
		value.Symbol = ""
	}
	value.Tags = strings.Join(Parse(value.Tags), " ")
	t := strings.Fields(value.Tags)
	if len(t) > MaxTags {
		value.Tags = strings.Join(t[:MaxTags], " ")
	}
	return value
}

func SetFolder(path string, value FolderStyle) error {
	return change(func(m map[string]Mark) {
		path = filepath.Clean(path)
		mark := m[path]
		mark.Folder = cleanFolderStyle(value)
		put(m, path, mark)
	})
}

// LibraryMark returns a copy of the file's own mark with local folder tags
// inherited from its ancestors. It never writes those tags to the file mark.
func LibraryMark(root, path string) Mark {
	mu.Lock()
	defer mu.Unlock()
	root, path = filepath.Clean(root), filepath.Clean(path)
	mark := all[path]
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return mark
	}
	tags := slices.Clone(mark.Tags)
	for at := filepath.Dir(path); ; at = filepath.Dir(at) {
		for _, tag := range strings.Fields(all[at].Folder.Tags) {
			if !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
		}
		if at == root {
			break
		}
	}
	mark.Tags = tags
	return mark
}

// MoveFolder transfers path-indexed metadata in one transaction after the
// directory has moved. Existing links can find a moved child by its old
// folder prefix, but they still have to verify the target page ID.
func MoveFolder(old, next string, value FolderStyle) error {
	old, next = filepath.Clean(old), filepath.Clean(next)
	if old == next {
		return SetFolder(next, value)
	}
	return change(func(m map[string]Mark) {
		moves := map[string]Mark{}
		for path, mark := range m {
			if path == old || strings.HasPrefix(path, old+string(filepath.Separator)) {
				moves[next+strings.TrimPrefix(path, old)] = mark
				// Preserve hints from an earlier document or folder that used this path.
				put(m, path, Mark{StudyMoves: mark.StudyMoves, FolderMoves: mark.FolderMoves})
			}
		}
		for path, mark := range moves {
			existing := m[path]
			mark.StudyMoves = mergeLocalHints(existing.StudyMoves, mark.StudyMoves)
			mark.FolderMoves = mergeLocalHints(existing.FolderMoves, mark.FolderMoves)
			put(m, path, mark)
		}
		a := m[next]
		a.Folder = cleanFolderStyle(value)
		put(m, next, a)
		a = m[old]
		a.FolderMoves = mergeLocalHints(a.FolderMoves, []string{next})
		put(m, old, a)
	})
}

func mergeLocalHints(first, second []string) []string {
	out := slices.Clone(first)
	for _, v := range second {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	if len(out) > 8 {
		out = out[len(out)-8:]
	}
	return out
}
