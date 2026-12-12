//go:build tabletpreview

package ui

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTabletOpenWithWaitsForHomeSave(t *testing.T) {
	var viewed string
	captureStyledHTML(t, &viewed)
	a := newSharedApp(t)
	q := documentQueue{files: make(chan sharedDocument, 1)}
	in := &incomingStream{Reader: strings.NewReader("<p>Queued note</p>")}
	q.offer(sharedDocument{in, "later.html", "text/html", false})
	a.homeUI.saving = true
	q.poll(a)
	if len(q.files) != 1 || in.closed || a.loading != "" {
		t.Fatal("Open with must not start while the Home save is outstanding")
	}
	a.homeUI.saving = false
	drainIncoming(t, a, &q)
	if len(q.files) != 0 || !in.closed || filepath.Base(viewed) != "later.html" {
		t.Fatal("queued document was not opened after the save")
	}
}
