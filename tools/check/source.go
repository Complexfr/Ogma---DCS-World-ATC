package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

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
		case *ast.ParenExpr:
			t = x.X
		case *ast.IndexExpr: // list[T]
			t = x.X
		case *ast.IndexListExpr: // pair[K, V]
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
	held    map[string]map[string]bool // file -> types it declares (true) or only gives methods to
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
				s.classes[dir][c], held[c], n = true, held[c], c+"."+n
			}
			s.paths[dir+" "+n] = max(s.paths[dir+" "+n], paths(d))
		case *ast.GenDecl:
			for _, x := range d.Specs {
				switch x := x.(type) {
				case *ast.TypeSpec:
					held[x.Name.Name] = true
				case *ast.ValueSpec:
					s.literals(dir+" "+x.Names[0].Name, x)
				}
			}
		}
	}
	s.held[name] = held
}

// literals counts the paths of the functions written inside a variable, such as a table of
// commands. The ones inside a function count with it.
func (s *source) literals(name string, x ast.Node) {
	key := ""
	ast.Inspect(x, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.KeyValueExpr:
			if k, ok := x.Key.(*ast.BasicLit); ok {
				key = "[" + k.Value + "]"
			}
		case *ast.FuncLit:
			s.paths[name+key] = max(s.paths[name+key], paths(x))
			return false
		}
		return true
	})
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

var reSystem = regexp.MustCompile(`(_windows|_unix|_other)?\.go$`)

// misnamed lists the classes declared in a file that does not have their name, in lower case.
func (s *source) misnamed() (bad []string) {
	for _, name := range slices.Sorted(maps.Keys(s.held)) {
		for _, t := range slices.Sorted(maps.Keys(s.held[name])) {
			want := strings.ToLower(t)
			if s.held[name][t] && s.classes[path.Dir(name)][t] && reSystem.ReplaceAllString(path.Base(name), "") != want {
				bad = append(bad, fmt.Sprintf("%s: %s goes in %s.go", name, t, want))
			}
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
