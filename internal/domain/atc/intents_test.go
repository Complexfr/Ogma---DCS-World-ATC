package atc

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ogma/internal/domain/phrase"
)

// answeredElsewhere are the requests without an entry in actions, and what answers them.
var answeredElsewhere = map[string]string{
	"hung": "procs", "dearmed": "procs", "cable": "procs", "bird": "procs", "pirep": "procs", "nordo": "procs",
	"local": "Vectors.Local",
	"myalt": "plainTalk", "number": "plainTalk", "rwychange": "plainTalk", "rwystate": "plainTalk", "turnafter": "plainTalk",
	"squawking": "carryOut", "noxp": "carryOut",
	"affirm": "an acknowledgement", "negative": "an acknowledgement", "ack": "an acknowledgement",
}

// Every request of the catalogue has an answer, and only one.
func TestIntentsAnswered(t *testing.T) {
	for in := range phrase.Intents {
		if (actions[in] != nil) == (answeredElsewhere[in] != "") {
			t.Errorf("%s: give it an entry in actions, or say in answeredElsewhere what answers it", in)
		}
	}
	for in := range actions {
		if _, ok := phrase.Intents[in]; !ok {
			t.Errorf("%s is answered, but is not in phrase.Intents", in)
		}
	}
	for in := range answeredElsewhere {
		if _, ok := phrase.Intents[in]; !ok {
			t.Errorf("%s is not in phrase.Intents", in)
		}
	}
}

// Every name of a request written in the code is in the catalogue: a mistyped one would never match, and
// nothing would say so. Every request of the catalogue has a sentence that asks for it.
func TestIntentNames(t *testing.T) {
	ruled := map[string]bool{}
	err := filepath.WalkDir("..", func(f string, d os.DirEntry, err error) error {
		if err != nil || filepath.Ext(f) != ".go" || strings.HasSuffix(f, "_test.go") {
			return err
		}
		if slices.Contains([]string{"side.go", "guard.go"}, filepath.Base(f)) {
			return nil // orders to the stations without an airfield, see nlu.OrdersOf
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, f, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			for _, x := range intentsIn(n) {
				in, _ := strconv.Unquote(x.Value)
				if _, ok := phrase.Intents[in]; !ok && in != "" {
					t.Errorf("%s: %q is not in phrase.Intents", set.Position(x.Pos()), in)
				}
				if c, ok := n.(*ast.CallExpr); ok && called(c) == "rl" {
					ruled[in] = true
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for in := range phrase.Intents {
		if !ruled[in] && in != "local" { // found by its point, not by a sentence: nlu.localReader
			t.Errorf("no sentence asks for %s", in)
		}
	}
}

// called is the name of the function called.
func called(c *ast.CallExpr) string {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

// intentsIn gives the texts that n uses as the name of a request.
func intentsIn(n ast.Node) (l []*ast.BasicLit) {
	add := func(xs ...ast.Expr) {
		for _, x := range xs {
			if s, ok := x.(*ast.BasicLit); ok && s.Kind == token.STRING {
				l = append(l, s)
			}
		}
	}
	intent := func(x ast.Expr) bool {
		s, ok := x.(*ast.SelectorExpr)
		return ok && s.Sel.Name == "Intent"
	}
	switch n := n.(type) {
	case *ast.BinaryExpr:
		if intent(n.X) {
			add(n.Y)
		}
	case *ast.SwitchStmt:
		if n.Tag != nil && intent(n.Tag) {
			for _, c := range n.Body.List {
				add(c.(*ast.CaseClause).List...)
			}
		}
	case *ast.AssignStmt:
		for i, x := range n.Lhs {
			if intent(x) && i < len(n.Rhs) {
				add(n.Rhs[i])
			}
		}
	case *ast.KeyValueExpr:
		if k, ok := n.Key.(*ast.Ident); ok && k.Name == "Intent" {
			add(n.Value)
		}
	case *ast.CallExpr:
		switch called(n) {
		case "rl":
			add(n.Args[0])
		case "near":
			add(n.Args...)
		case "oneOf":
			if intent(n.Args[0]) {
				add(n.Args[1:]...)
			}
		}
	case *ast.ValueSpec: // var replaces = map[string]bool{"ifr": true...}
		if c, ok := lastValue(n).(*ast.CompositeLit); ok && slices.Contains([]string{"replaces", "actions", "examples"}, n.Names[0].Name) {
			for _, x := range c.Elts {
				add(x.(*ast.KeyValueExpr).Key)
			}
		}
	}
	return
}

func lastValue(v *ast.ValueSpec) ast.Expr {
	if len(v.Values) == 0 {
		return nil
	}
	return v.Values[len(v.Values)-1]
}
