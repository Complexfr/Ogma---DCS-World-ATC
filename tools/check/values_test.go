package main

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestValuesOf(t *testing.T) {
	types, places := known("[FA-18, F/A-18]\n[Mi-]\n"), known("[all]\n[Kola]\n[Kola: Norway]\n")
	for code, want := range map[string]int{
		"d < 5*geo.Nm":                         1,
		"d < geo.Nm*1.5":                       1,
		"d < 5*Nm":                             1,
		"time.Since(at) > 20*time.Second":      1,
		"time.Duration(3) * time.Minute":       0, // converts a number
		"d/geo.Nm < 5":                         0,
		"d < config.Spacing.Close":             0,
		`typ == "FA-18C_hornet"`:               1,
		`strings.HasPrefix(typ, "MI-8")`:       1,
		`land != "Kola" || country=="Norway"`:  2,
		`kind == "all" || name == "mission"`:   0,
		`func() { switch x { case "Kola": } }`: 1,
		`fieldNamed("Kola", "Ivalo")`:          0, // a place, not a rule
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "", "package p\nvar x = "+code, 0)
		if err != nil {
			t.Fatal(err)
		}
		if l := valuesOf(f, types, places); len(l) != want {
			t.Errorf("%s: %v, want %d", code, l, want)
		}
	}
	for file, want := range map[string]bool{"internal/app/app.go": false, "internal/app/app_test.go": true, "internal/domain/sim/sim.go": true, "tools/check/main.go": true} {
		if exempt(file) != want {
			t.Error(file)
		}
	}
}
