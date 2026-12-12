package marks

import (
	"path/filepath"
	"slices"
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
		for _, next := range all[queue[i]].StudyMoves {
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
