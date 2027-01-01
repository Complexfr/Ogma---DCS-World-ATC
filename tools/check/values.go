package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"ogma/assets"
	"ogma/internal/config"
)

// exempt are the files that may write values: the tests, and the simulator, whose flights
// are scripts.
func exempt(file string) bool {
	return !strings.HasPrefix(file, "internal/") || strings.HasSuffix(file, "_test.go") ||
		strings.HasPrefix(file, "internal/testkit/") || strings.HasPrefix(file, "internal/domain/sim/") || strings.HasPrefix(file, "internal/config/")
}

// written lists the values found in the code instead of assets/config.
func written() (bad []string) {
	types, places := known(assets.Aircraft), known(assets.Theatres)
	for _, f := range goFiles() {
		if exempt(f) {
			continue
		}
		set := token.NewFileSet()
		t, err := parser.ParseFile(set, f, nil, 0)
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		for _, x := range valuesOf(t, types, places) {
			bad = append(bad, fmt.Sprintf("%s:%d: %s", f, set.Position(x.at).Line, x.why))
		}
	}
	return
}

// known lists the names of the sections of a file, in small letters: "FA-18, F/A-18" and
// "Kola: Norway" have two each.
func known(text string) (l []string) {
	sections, err := config.Sections(text)
	if err != nil {
		return nil // Ogma does not start, and the tests say why
	}
	for _, s := range sections {
		for _, x := range strings.FieldsFunc(s.Name, func(r rune) bool { return r == ',' || r == ':' }) {
			if x = strings.ToLower(strings.TrimSpace(x)); x != "all" {
				l = append(l, x)
			}
		}
	}
	return l
}

type value struct {
	at  token.Pos
	why string
}

// valuesOf finds the distances and the delays of a file, and the tests on the name of an
// aircraft or of a map.
func valuesOf(t *ast.File, types, places []string) (l []value) {
	ast.Inspect(t, func(n ast.Node) bool {
		if b, ok := n.(*ast.BinaryExpr); ok && b.Op == token.MUL && (isNumber(b.X) && isUnit(b.Y) || isUnit(b.X) && isNumber(b.Y)) {
			l = append(l, value{b.Pos(), "a distance or a delay: put it in rules.ini"})
		}
		for _, x := range tested(n) {
			s, ok := x.(*ast.BasicLit)
			if !ok || s.Kind != token.STRING {
				continue
			}
			name, _ := strconv.Unquote(s.Value)
			name = strings.ToLower(name)
			if slices.ContainsFunc(types, func(p string) bool { return strings.HasPrefix(name, p) }) {
				l = append(l, value{x.Pos(), "a test on " + s.Value + ": add what it means to aircraft.ini"})
			} else if slices.Contains(places, name) {
				l = append(l, value{x.Pos(), "a test on " + s.Value + ": add what it means to theatres.ini"})
			}
		}
		return true
	})
	return l
}

// tested gives what an instruction compares.
func tested(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.BinaryExpr:
		if n.Op == token.EQL || n.Op == token.NEQ {
			return []ast.Expr{n.X, n.Y}
		}
	case *ast.CaseClause:
		return n.List
	case *ast.CallExpr:
		if f, ok := n.Fun.(*ast.SelectorExpr); ok && slices.Contains([]string{"HasPrefix", "HasSuffix", "Contains", "EqualFold"}, f.Sel.Name) {
			return n.Args
		}
	}
	return nil
}

func isNumber(x ast.Expr) bool {
	b, ok := x.(*ast.BasicLit)
	return ok && (b.Kind == token.INT || b.Kind == token.FLOAT)
}

// isUnit recognises time.Second and the others, and geo.Nm, also inside geo.
func isUnit(x ast.Expr) bool {
	if i, ok := x.(*ast.Ident); ok {
		return i.Name == "Nm"
	}
	s, ok := x.(*ast.SelectorExpr)
	return ok && slices.Contains([]string{"Nm", "Hour", "Minute", "Second", "Millisecond", "Microsecond"}, s.Sel.Name)
}
