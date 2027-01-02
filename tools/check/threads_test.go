package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func fileOf(t *testing.T, code string) *ast.File {
	f, err := parser.ParseFile(token.NewFileSet(), "a.go", "package p\n"+code, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestLocksKept(t *testing.T) {
	for code, want := range map[string]int{
		"func f() { a.Mu.Lock(); defer a.Mu.Unlock(); g() }":                      0,
		"func f() { a.Mu.RLock(); defer a.Mu.RUnlock(); g() }":                    0,
		"func f() { a.Under(g) }":                                                 0,
		"func f() { a.Mu.Lock(); g(); a.Mu.Unlock() }":                            2,
		"func f() { a.Mu.Lock(); defer b.Mu.Unlock() }":                           1,
		"func f() { a.Mu.Lock(); if x { a.Mu.Unlock(); return }; g() }":           2,
		"func f() { switch { case x: a.Mu.Lock() } }":                             1,
		"func f() { go func() { a.Mu.Lock(); g(); defer a.Mu.Unlock() }() }":      1,
		"func f() { select { case <-c: a.Mu.Lock(); defer a.Mu.Unlock(); g() } }": 0,
		"func f() { if a.Mu.Lock(); busy { return } }":                            1,
		"func f() { if a.Mu.TryLock() { g() } }":                                  1,
		"func f() { if a.Mu.TryLock() { defer a.Mu.Unlock(); g() } }":             1,
		"func f() { for a.Mu.Lock(); ; { g() } }":                                 1,
		"func f() { defer a.Mu.Lock(); defer a.Mu.TryLock() }":                    2,
		"func f() { a.Mu.Lock(); defer a.Mu.Unlock(); defer a.Mu.Lock() }":        1,
		"func f() { defer a.Mu.Unlock() }":                                        0,
	} {
		if got := kept(fileOf(t, code)); len(got) != want {
			t.Errorf("%s: %d found, want %d", code, len(got), want)
		}
	}
}

func TestLooseWork(t *testing.T) {
	for code, want := range map[string]int{
		"func f() { a.Life.Go(g); a.Life.Pause(x) }":          0,
		"func f() { go g() }":                                 1,
		"func f() { for { g(); time.Sleep(x) } }":             1,
		"var l = map[string]func(){\"a\": func() { go g() }}": 1,
		"import clock \"time\"; func f() { clock.Sleep(x) }":  1,
		"import . \"time\"; func f() { Sleep(x) }":            1,
		"import \"time\"; func f() { time.Sleep(x) }":         1,
	} {
		f := fileOf(t, code)
		if got := loose(f.Decls[len(f.Decls)-1], sleeps(f)); len(got) != want {
			t.Errorf("%s: %d found, want %d", code, len(got), want)
		}
	}
}
