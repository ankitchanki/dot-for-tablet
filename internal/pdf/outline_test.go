package pdf

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReadOutline(t *testing.T) {
	got, err := ReadOutline("testdata/outline.pdf")
	if err != nil {
		t.Fatal(err)
	}
	want := []OutlineEntry{
		{Title: "Chapter One", Page: 0},
		{Title: "Nested Section", Page: 1, Depth: 1},
		{Title: "Chapter Two", Page: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("outline = %+v, want %+v", got, want)
	}
}

func TestCleanOutlineTitle(t *testing.T) {
	if title := cleanOutlineTitle("  शब्द \n\t one\x00  "); title != "शब्द one" {
		t.Fatalf("normalized title %q", title)
	}
	if n := utf8.RuneCountInString(cleanOutlineTitle(strings.Repeat("अ", 901))); n != outlineMaxTitle {
		t.Fatalf("unbounded title %d", n)
	}
}
