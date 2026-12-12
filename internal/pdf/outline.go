package pdf

import (
	"strings"
	"unicode"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

const (
	outlineMaxEntries = 256
	outlineMaxDepth   = 10
	outlineMaxTitle   = 120
)

// OutlineEntry points only to a zero-indexed page in the original PDF.
type OutlineEntry struct {
	Title string
	Page  int
	Depth int
}

// ReadOutline reads a bounded prefix of the embedded bookmarks. It never
// executes a bookmark action, imports remote files or opens a browser.
// Callers should run this on demand off the frame goroutine.
func ReadOutline(path string) ([]OutlineEntry, error) {
	eng.Lock()
	defer eng.Unlock()
	inst, doc, err := open(path)
	if err != nil {
		return nil, err
	}
	pages, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc})
	if err != nil {
		return nil, err
	}
	var entries []OutlineEntry
	seen := make(map[references.FPDF_BOOKMARK]bool)
	visited := 0
	var walk func(*references.FPDF_BOOKMARK, int)
	walk = func(parent *references.FPDF_BOOKMARK, depth int) {
		if depth >= outlineMaxDepth || visited >= outlineMaxEntries {
			return
		}
		child, err := inst.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{Document: doc, Bookmark: parent})
		if err != nil || child == nil {
			return
		}
		for p := child.Bookmark; p != nil && visited < outlineMaxEntries && !seen[*p]; {
			seen[*p] = true
			visited++
			page := -1
			// Only accept a local GoTo if this bookmark uses an action.
			allow := true
			if action, err := inst.FPDFBookmark_GetAction(&requests.FPDFBookmark_GetAction{Bookmark: *p}); err != nil {
				allow = false
			} else if action != nil && action.Action != nil {
				kind, err := inst.FPDFAction_GetType(&requests.FPDFAction_GetType{Action: *action.Action})
				allow = err == nil && kind != nil && kind.Type == enums.FPDF_ACTION_ACTION_GOTO
			}
			if allow {
				dest, err := inst.FPDFBookmark_GetDest(&requests.FPDFBookmark_GetDest{Document: doc, Bookmark: *p})
				if err == nil && dest != nil && dest.Dest != nil {
					index, err := inst.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{Document: doc, Dest: *dest.Dest})
					if err == nil && index != nil && index.Index >= 0 && index.Index < pages.PageCount {
						page = index.Index
					}
				}
			}
			if page >= 0 {
				title, err := inst.FPDFBookmark_GetTitle(&requests.FPDFBookmark_GetTitle{Bookmark: *p})
				if err == nil && title != nil {
					if s := cleanOutlineTitle(title.Title); s != "" {
						entries = append(entries, OutlineEntry{Title: s, Page: page, Depth: depth})
					}
				}
			}
			walk(p, depth+1)
			next, err := inst.FPDFBookmark_GetNextSibling(&requests.FPDFBookmark_GetNextSibling{Document: doc, Bookmark: *p})
			if err != nil || next == nil {
				return
			}
			p = next.Bookmark
		}
	}
	walk(nil, 0)
	return entries, nil
}

func cleanOutlineTitle(title string) string {
	var b strings.Builder
	n := 0
	space := false
	for _, r := range title {
		if n == outlineMaxTitle {
			break
		}
		if unicode.IsSpace(r) {
			space = n > 0
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		if space {
			if n+1 == outlineMaxTitle {
				break
			}
			b.WriteByte(' ')
			n++
			space = false
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}
