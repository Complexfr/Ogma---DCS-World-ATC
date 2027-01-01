package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// With an empty module cache, go prints "go: downloading..." next to its answer.
func TestOutput(t *testing.T) {
	switch code := os.Getenv("OGMA_CHECK_EXIT"); code {
	case "0", "1":
		fmt.Fprintln(os.Stderr, "go: downloading example.com/x v1.0.0")
		fmt.Println("ogma/assets")
		os.Exit(int(code[0] - '0'))
	}
	run := func(code string) (string, error) {
		return output([]string{"OGMA_CHECK_EXIT=" + code}, os.Args[0], "-test.run=^TestOutput$")
	}
	if out, err := run("0"); err != nil || out != "ogma/assets\n" {
		t.Errorf("success: %q, %v; want the answer alone", out, err)
	}
	if out, err := run("1"); err == nil || !strings.Contains(out, "ogma/assets") || !strings.Contains(out, "go: downloading") {
		t.Errorf("failure: %q, %v; want everything that was printed", out, err)
	}
}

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
		{domain, "ogma/internal/config", true}, {"ogma/internal/app", "ogma/internal/config", true}, {"ogma/internal/config", "ogma/assets", true}, {"ogma/internal/config", domain, false},
	} {
		if why := misplaced(c.from, c.to); (why == "") != c.ok {
			t.Errorf("%s imports %s: %q", c.from, c.to, why)
		}
	}
}
