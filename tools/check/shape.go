package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
)

// Beyond this number of paths, a function is too long to be read and tested.
const maxPaths = 15

// Functions written before the limit, with their number of paths. The list only shrinks.
const tolerated = "tools/check/complex.txt"

// receiver names the class of a method, "" for a function.
func receiver(f *ast.FuncDecl) string {
	if f.Recv == nil {
		return ""
	}
	t := f.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

// paths counts the independent paths through a function (cyclomatic complexity).
func paths(f ast.Node) int {
	n := 1
	ast.Inspect(f, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			n++
		case *ast.CaseClause:
			if x.List != nil {
				n++
			}
		case *ast.CommClause:
			if x.Comm != nil {
				n++
			}
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				n++
			}
		}
		return true
	})
	return n
}

// source is what the rules below look at in the code.
type source struct {
	classes map[string]map[string]bool // package -> its classes, types with methods
	held    map[string]map[string]bool // file -> types it declares or gives methods to
	paths   map[string]int             // function -> number of paths
}

func (s *source) read(name string, f *ast.File) {
	dir, held := path.Dir(name), map[string]bool{}
	if s.classes[dir] == nil {
		s.classes[dir] = map[string]bool{}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			n := d.Name.Name
			if c := receiver(d); c != "" {
				s.classes[dir][c], held[c], n = true, true, c+"."+n
			}
			s.paths[dir+" "+n] = max(s.paths[dir+" "+n], paths(d))
		case *ast.GenDecl:
			for _, x := range d.Specs {
				if t, ok := x.(*ast.TypeSpec); ok {
					held[t.Name.Name] = true
				}
			}
		}
	}
	s.held[name] = held
}

// readSource reads the program, without its tests.
func readSource() (*source, error) {
	s := &source{map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]int{}}
	for _, name := range goFiles() {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			return nil, err
		}
		s.read(name, f)
	}
	return s, nil
}

// crowded lists the files that hold several classes. A class may take several files, and
// plain data may stay next to the class that uses it.
func (s *source) crowded() (bad []string) {
	for _, name := range slices.Sorted(maps.Keys(s.held)) {
		var l []string
		for t := range s.held[name] {
			if s.classes[path.Dir(name)][t] {
				l = append(l, t)
			}
		}
		if len(l) > 1 {
			slices.Sort(l)
			bad = append(bad, name+": "+strings.Join(l, ", "))
		}
	}
	return
}

// tangled lists the functions above the limit, and what must leave the list of the
// tolerated ones.
func (s *source) tangled(old map[string]int) (bad []string) {
	for _, f := range slices.Sorted(maps.Keys(s.paths)) {
		n, was := s.paths[f], old[f]
		switch {
		case was == 0 && n > maxPaths:
			bad = append(bad, fmt.Sprintf("%s: %d paths, split it (%d at most)", f, n, maxPaths))
		case was > 0 && n > was:
			bad = append(bad, fmt.Sprintf("%s: %d paths, it had %d, split it", f, n, was))
		case was > 0 && n < was:
			bad = append(bad, fmt.Sprintf("%s: only %d paths now, update %s", f, n, tolerated))
		}
	}
	for _, f := range slices.Sorted(maps.Keys(old)) {
		if s.paths[f] == 0 {
			bad = append(bad, f+": no longer exists, remove it from "+tolerated)
		}
	}
	return
}

// readTolerated reads lines such as "23 internal/domain/atc Engine.Tick".
func readTolerated() map[string]int {
	m := map[string]int{}
	f, err := os.Open(tolerated)
	if err != nil {
		return m
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		n := 0
		fmt.Sscan(s.Text(), &n)
		if _, name, ok := strings.Cut(s.Text(), " "); ok && n > 0 {
			m[name] = n
		}
	}
	return m
}

func shape() {
	s, err := readSource()
	if err != nil {
		report("the code can be read", "", err)
		return
	}
	rule("one class per file", s.crowded())
	rule(fmt.Sprintf("no function has more than %d paths, except the older ones of %s", maxPaths, tolerated), s.tangled(readTolerated()))
}
