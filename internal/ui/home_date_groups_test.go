//go:build tabletpreview

package ui

import (
	"path/filepath"
	"testing"
	"time"

	"dot/internal/marks"
	"gioui.org/io/input"
	"gioui.org/layout"
)

func TestLibraryDateGroupingUsesLastModifiedLocalTime(t *testing.T) {
	a := newSharedApp(t)
	tz := time.FixedZone("IST", 5*3600+30*60)
	janUTC := time.Date(2025, 12, 31, 20, 0, 0, 0, time.UTC)
	decUTC := janUTC.Add(-4 * time.Hour)
	key, label := modifiedLibraryGroup(janUTC, tz, "date")
	if key != "2026-01-01" || label != "1 January 2026" {
		t.Fatalf("local calendar grouping wrong: %s, %s", key, label)
	}
	key, _ = modifiedLibraryGroup(time.Time{}, tz, "month")
	if key != "unknown" {
		t.Fatal("invented a modified date")
	}
	base := a.cfg.Dir()
	p1 := &noteInfo{path: filepath.Join(base, "pin.dott"), mod: decUTC}
	j := &noteInfo{path: filepath.Join(base, "Jan.dott"), mod: janUTC}
	d := &noteInfo{path: filepath.Join(base, "Dec.dott"), mod: decUTC}
	a.homeUI.dateGroups.mode, a.homeUI.dateGroups.filter = "month", "2026-01"
	list, pinned := a.filteredLibraryDates([]*noteInfo{p1, j, d}, 1, tz)
	if len(list) != 1 || list[0] != j || pinned != 0 {
		t.Fatal("month filter or pinned boundary incorrect")
	}
	a.homeUI.dateGroups.filter = "2025-12"
	list, pinned = a.filteredLibraryDates([]*noteInfo{p1, j, d}, 1, tz)
	if len(list) != 2 || list[0] != p1 || list[1] != d || pinned != 1 {
		t.Fatal("month filter did not keep matching pins")
	}
}

func TestLibraryModifiedChoicesAndTagsCombine(t *testing.T) {
	a := newSharedApp(t)
	a.home = true
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer marks.Load()
	h := &a.homeUI
	base := a.cfg.Dir()
	one := &noteInfo{path: filepath.Join(base, "Indian History.dott"), name: "Indian History", loaded: true, mod: time.Date(2026, 1, 2, 18, 0, 0, 0, time.Local)}
	two := &noteInfo{path: filepath.Join(base, "World History.dott"), name: "World History", loaded: true, mod: one.mod.AddDate(0, -1, 0)}
	three := &noteInfo{path: filepath.Join(base, "Art.dott"), name: "Art", loaded: true, mod: one.mod}
	h.notes, h.all = []*noteInfo{one, three, two}, []*noteInfo{one, three, two}
	if err := marks.AddTags(one.path, "exam"); err != nil {
		t.Fatal(err)
	}
	if err := marks.AddTags(two.path, "exam"); err != nil {
		t.Fatal(err)
	}
	var router input.Router
	g := layout.Context{Source: router.Source()}
	h.dateGroups.month.Click()
	if !a.libraryDateFilterClicks(g) || h.dateGroups.mode != "month" || a.cfg.LibraryDateOrder != "month" {
		t.Fatal("month view not saved")
	}
	h.dateGroups.filter = "2026-01"
	got, _ := a.notesToShow("#exam")
	if len(got) != 1 || got[0] != one {
		t.Fatal("tag and modified month filters were not intersected")
	}
	h.dateGroups.clear.Click()
	a.libraryDateFilterClicks(g)
	got, _ = a.notesToShow("#exam")
	if len(got) != 2 {
		t.Fatal("clear month did not preserve tag search")
	}
	a.sortNotes(true)
	if h.dateGroups.mode != "" || h.dateGroups.filter != "" || a.cfg.LibraryDateOrder != "" {
		t.Fatal("A–Z did not clear date grouping")
	}
}
