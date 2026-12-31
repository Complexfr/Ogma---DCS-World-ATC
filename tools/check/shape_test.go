package main

import (
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

func sourceOf(t *testing.T, files map[string]string) *source {
	s := &source{map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]int{}}
	for name, code := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, "package p\n"+code, 0)
		if err != nil {
			t.Fatal(err)
		}
		s.read(name, f)
	}
	return s
}

func TestOneClassPerFile(t *testing.T) {
	s := sourceOf(t, map[string]string{
		"p/plane.go": "type plane struct{}\ntype wheel struct{}\nfunc (p *plane) fly() {}",
		"p/more.go":  "func (p *plane) land() {}",
		"p/both.go":  "type list[T any] struct{}\nfunc (l *list[T]) add() {}\nfunc (p *plane) taxi() {}",
		"q/plane.go": "type plane struct{}\ntype engine struct{}\nfunc (e engine) run() {}",
	})
	if got := s.crowded(); !slices.Equal(got, []string{"p/both.go: list, plane"}) {
		t.Errorf("crowded: %q", got)
	}
}

func TestPaths(t *testing.T) {
	s := sourceOf(t, map[string]string{"p/a.go": `
func straight() {}
func (x T) mixed(a, b bool, c chan int) {
	if a && b || !a {
		for range 3 {
		}
	}
	switch { case a: case b: default: }
	select { case <-c: default: }
	func() { if a {} }()
}`})
	if s.paths["p straight"] != 1 || s.paths["p T.mixed"] != 9 {
		t.Errorf("paths: %v", s.paths)
	}
}

func TestTolerated(t *testing.T) {
	s := &source{paths: map[string]int{"p new": maxPaths + 1, "p small": maxPaths, "p same": 40, "p worse": 31, "p better": 20}}
	got := strings.Join(s.tangled(map[string]int{"p same": 40, "p worse": 30, "p better": 30, "p gone": 22}), "\n")
	for _, want := range []string{"p new: 16 paths", "p worse: 31", "p better: only 20", "p gone: no longer"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing from:\n%s", want, got)
		}
	}
	if strings.Contains(got, "small") || strings.Contains(got, "same") {
		t.Errorf("too strict:\n%s", got)
	}
}
