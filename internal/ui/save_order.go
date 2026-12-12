package ui

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"dot/internal/document"
)

var errSaveSuperseded = errors.New("newer notebook already saved")

// A background save, a save on Home/close and the two sides of split
// view may all write the same path. Reserve order on the UI goroutine,
// not when (possibly slow) thumbnail and PDF encoding happen to finish.
var notebookWrites = struct {
	sync.Mutex
	byPath map[string]*writeOrder
}{byPath: make(map[string]*writeOrder)}

type writeOrder struct {
	issued, active uint64 // guarded by notebookWrites
	publish        sync.Mutex
	committed      uint64 // guarded by publish
	pending        map[uint64]*notebookWrite
}

// The returned function must run once. Never wait for an older encode, and
// don't discard a useful earlier snapshot if the newer write failed.
type notebookWrite struct {
	done chan struct{}
	err  error // read only after done closes
}

func activeNotebookWrites(include func(string) bool) []*notebookWrite {
	notebookWrites.Lock()
	defer notebookWrites.Unlock()
	var result []*notebookWrite
	for path, state := range notebookWrites.byPath {
		if include(path) {
			for _, write := range state.pending {
				result = append(result, write)
			}
		}
	}
	return result
}

func reserveNotebookSave(path string) func(*document.Document) error {
	key := filepath.Clean(path)
	notebookWrites.Lock()
	s := notebookWrites.byPath[key]
	if s == nil {
		s = &writeOrder{pending: make(map[uint64]*notebookWrite)}
		notebookWrites.byPath[key] = s
	}
	s.issued++
	s.active++
	ticket := s.issued
	flight := &notebookWrite{done: make(chan struct{})}
	s.pending[ticket] = flight
	notebookWrites.Unlock()
	return func(d *document.Document) (result error) {
		defer func() {
			notebookWrites.Lock()
			flight.err = result
			close(flight.done)
			delete(s.pending, ticket)
			s.active--
			if s.active == 0 {
				delete(notebookWrites.byPath, key)
			}
			notebookWrites.Unlock()
		}()
		data, err := encodeDoc(d, path)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(path), 0755)
		}

		// Only serialize the actual file publication for the same path;
		// the same .tmp file must never have two simultaneous writers.
		s.publish.Lock()
		defer s.publish.Unlock()
		if ticket < s.committed {
			return errSaveSuperseded
		}
		if err == nil {
			err = writeAtomic(path, data)
		}
		if err == nil {
			s.committed = ticket
		}
		return err
	}
}
