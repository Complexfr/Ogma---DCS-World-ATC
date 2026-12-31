package main

import "testing"

func TestMisplaced(t *testing.T) {
	const domain, adapter = "ogma/internal/domain/atc", "ogma/internal/adapter/dcs"
	for _, c := range []struct {
		from, to string
		ok       bool
	}{
		{domain, "fmt", true}, {domain, "ogma/assets", true}, {domain, "ogma/internal/domain/geo", true},
		{domain, "os", false}, {domain, "archive/zip", false}, {domain, "net/http", false}, {domain, "github.com/x/y", false},
		{domain, adapter, false}, {domain, "ogma/internal/app", false}, {domain, "ogma/internal/testkit", false},
		{adapter, "os", true}, {adapter, domain, true}, {adapter, "ogma/internal/app", false},
		{"ogma/internal/domain", "os", false}, {adapter, "ogma/internal/app/shell", false}, {"ogma/internal/adapter", "ogma/internal/app", false},
		{"ogma/internal/app", adapter, true}, {"ogma/internal/app", "ogma/internal/testkit/simkit", false},
		{"ogma/internal/testkit/simkit", "ogma/internal/testkit", true}, {"ogma/assets", domain, false},
	} {
		if why := misplaced(c.from, c.to); (why == "") != c.ok {
			t.Errorf("%s imports %s: %q", c.from, c.to, why)
		}
	}
}
