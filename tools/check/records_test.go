package main

import (
	"slices"
	"testing"
)

func TestRecordSections(t *testing.T) {
	full := "# 1\n\n## Context\n\na\n\n## Decision\n\nb\n\n## Diagram\n\nc\n\n## Bug avoided\n\nd\n\n## Guard\n\ne\n\n## Consequences\n\nf\n"
	if l := missing(full); len(l) != 0 {
		t.Error("complete record:", l)
	}
	if l := missing("# 1\n\n## Context\n\n## Decision\n\nb\n\n## Diagram\n\nc\n\n## Bug avoided\n\nd\n\n## Consequences\n\nf\n"); !slices.Equal(l, []string{"Context", "Guard"}) {
		t.Error("an empty section and a missing one:", l)
	}
}

func TestRecordIndex(t *testing.T) {
	index := "| [0001](0001-a.md) | x |\n| [0002](0002-b.md) | y |\n"
	for _, c := range []struct {
		names []string
		bad   int
	}{
		{[]string{"0001-a.md", "0002-b.md"}, 0},
		{[]string{"0001-a.md"}, 1},                           // a dead link
		{[]string{"0001-a.md", "0002-b.md", "0003-c.md"}, 1}, // not listed
		{[]string{"0001-a.md", "0002-b.md", "0002-c.md"}, 2}, // not listed, and the same number
	} {
		if l := unlisted(index, c.names); len(l) != c.bad {
			t.Errorf("%v: %q, want %d", c.names, l, c.bad)
		}
	}
}
