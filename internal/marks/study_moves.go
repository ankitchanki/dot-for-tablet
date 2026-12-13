package marks

import (
	"path/filepath"
	"slices"
	"strings"
)

const studyMoveLimit = 512

// addStudyMove records only a successful in-app rename. Several destinations
// may exist if a previous name is reused. The caller must still match the
// saved page ID; these hints alone never identify a document.
func addStudyMove(m map[string]Mark, old, next string) {
	if old == next {
		return
	}
	nMoves := 0
	for _, mark := range m {
		nMoves += len(mark.StudyMoves)
	}
	src := m[old]
	if nMoves >= studyMoveLimit {
		// Bound disk and memory use. A full index still supports current
		// paths, and a broken link is safer than guessing a replacement.
		return
	}
	if len(src.StudyMoves) < 8 && !slices.Contains(src.StudyMoves, next) {
		src.StudyMoves = append(slices.Clone(src.StudyMoves), next)
		put(m, old, src)
	}
}

// StudyMoveCandidates follows the small local rename history for a single
// requested link. There is no filesystem scan or automatic indexing.
func StudyMoveCandidates(path string) []string {
	mu.Lock()
	defer mu.Unlock()
	const maxCandidates = 12
	path = filepath.Clean(path)
	seen := map[string]bool{path: true}
	queue := []string{path}
	for i := 0; i < len(queue) && len(queue) < maxCandidates; i++ {
		current := queue[i]
		hints := slices.Clone(all[current].StudyMoves)
		for parent := filepath.Dir(current); parent != current; parent = filepath.Dir(parent) {
			rel, err := filepath.Rel(parent, current)
			if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				for _, move := range all[parent].FolderMoves {
					hints = append(hints, filepath.Join(move, rel))
				}
			}
			if filepath.Dir(parent) == parent {
				break
			}
		}
		for _, next := range hints {
			if len(queue) == maxCandidates {
				break
			}
			if next = filepath.Clean(next); !seen[next] {
				queue = append(queue, next)
				seen[next] = true
			}
		}
	}
	return queue[1:]
}
