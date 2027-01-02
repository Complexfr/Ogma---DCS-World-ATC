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
