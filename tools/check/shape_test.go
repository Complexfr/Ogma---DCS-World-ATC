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

// A class is found whatever the way its methods are written.
func TestReceivers(t *testing.T) {
	s := sourceOf(t, map[string]string{"p/a.go": `
type pair[K, V any] struct{}
type one[T any] struct{}
type plain struct{}
func (p *pair[K, V]) a() {}
func (p one[T]) b() {}
func (p (*plain)) c() {}`})
	if got := s.crowded(); !slices.Equal(got, []string{"p/a.go: one, pair, plain"}) {
		t.Errorf("crowded: %q", got)
	}
}

func TestClassFileName(t *testing.T) {
	const wheel = "type Wheel struct{}\nfunc (w Wheel) turn() {}"
	s := sourceOf(t, map[string]string{
		"p/wheel.go": wheel, "p/turns.go": "type size int\nfunc (w Wheel) again() {}", // the rest of a class goes where it wants
		"q/wheel_windows.go": wheel, "q/wheel_other.go": wheel,
		"r/car.go": wheel,
	})
	if got := s.misnamed(); !slices.Equal(got, []string{"r/car.go: Wheel goes in wheel.go"}) {
		t.Errorf("misnamed: %q", got)
	}
}

// The list of the older functions is not a way around the limit.
func TestGrown(t *testing.T) {
	before := map[string]int{"p a": 20, "p b": 20, "p T.moved": 18, "p T.worse": 18, "p gone": 25}
	now := map[string]int{"p a": 19, "p b": 21, "q T.moved": 18, "q T.worse": 19, "p new": 16}
	if got := strings.Join(grown(now, before), "\n"); got != "p b: 21 paths, 20 before: split it\np new: 16 paths, 0 before: split it\nq T.worse: 19 paths, 18 before: split it" {
		t.Error(got)
	}
	if got := grown(before, before); got != nil {
		t.Errorf("no change, but %q", got)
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
}
var alone = func(a bool) { if a {} }
var table = map[string]any{"x": 1, "y": wrap(func(a, b bool) { if a && b {} })}`})
	if s.paths["p alone"] != 2 || s.paths[`p table["y"]`] != 3 {
		t.Errorf("functions in variables: %v", s.paths)
	}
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
