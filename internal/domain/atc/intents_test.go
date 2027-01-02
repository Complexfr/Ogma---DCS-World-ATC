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
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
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

// What answers the requests without an entry in actions is really called.
func TestAnsweredElsewhere(t *testing.T) {
	heard := map[string]bool{}
	const air, ground = 900.0, 0.0
	for _, c := range []struct {
		agl           float64
		in, say, want string
	}{
		{air, "hung", "hung ordnance", "roger hung ordnance, master arm safe"},
		{ground, "dearmed", "dearm complete", "roger"},
		{air, "cable", "request arrested landing", "cable"},
		{air, "bird", "flock of birds near the runway", "bird condition moderate"},
		{air, "pirep", "moderate turbulence", "turbulence"},
		{air, "nordo", "request no radio arrival", "light signals"},
		{air, "myalt", "say my altitude", "I read "},
		{air, "number", "what number am I", "number 1"},
		{ground, "rwychange", "request another runway", "say requested runway"},
		{air, "rwystate", "is the runway clear", "is clear"},
		{ground, "turnafter", "request right turn after departure", "right turn after departure approved"},
	} {
		e, said := New(geo.Batumi), ""
		e.Out = func(_ *model.Pilot, s string) { said = s }
		lat, lon := geo.Batumi.Geo(geo.Vec{X: 1500, Y: 1500})
		for i := range 3 {
			e.Tr.SetOwn(traffic.Obs{ID: "1", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: 10 + c.agl, AGLm: c.agl}, time.Now().Add(time.Duration(i)*time.Second))
		}
		q := e.Hear(e.Pilot("own", "Colt 1-1"), "Batumi Tower, Colt 1-1, "+c.say)
		if heard[c.in] = true; q.Intent != c.in || !strings.Contains(said, c.want) {
			t.Errorf("%s: heard as %q, answer %q, want %q", c.say, q.Intent, said, c.want)
		}
	}
	for in, by := range answeredElsewhere {
		if (by == "procs" || by == "plainTalk") && !heard[in] {
			t.Errorf("%s: no example of it here", in)
		}
	}
}

// A request guessed from a message that is not clear is carried out once the pilot says "affirm".
func TestGuessCarriedOut(t *testing.T) {
	for _, c := range []struct{ phase, ask, want string }{
		{model.PhHold, "confirm ready for line-up", "line up and wait"},
		{model.PhRollout, "confirm runway vacated", "contact Batumi Ground"},
	} {
		e, said := New(geo.Batumi), ""
		e.Out = func(_ *model.Pilot, s string) { said = s }
		f := geo.Batumi
		e.Tr.SetOwn(traffic.Obs{ID: "1", Type: "F-16C_50", Lat: f.Lat, Lon: f.Lon + 0.01, AltM: 10}, time.Now())
		p := e.Pilot("own", "Colt 1-1")
		p.Phase, p.Svc, p.Rwy, p.Contacted, p.Greeted = c.phase, station.Tower, "13", true, true
		if e.Hear(p, "Colt 1-1, zorglub gloubi"); !strings.Contains(said, c.ask) {
			t.Errorf("%s: %q, want %q", c.phase, said, c.ask)
		}
		said = ""
		if e.Hear(p, "affirm"); !strings.Contains(said, c.want) {
			t.Errorf("%s: %q after affirm, want %q", c.phase, said, c.want)
		}
	}
}

// Every name of a request written in the code is in the catalogue: a mistyped one would never match, and
// nothing would say so. Every request of the catalogue has a sentence that asks for it.
func TestIntentNames(t *testing.T) {
	ruled := map[string]bool{}
	read := func(f string, d os.DirEntry, err error) error {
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
		within := ""
		ast.Inspect(file, func(n ast.Node) bool {
			if d, ok := n.(*ast.FuncDecl); ok {
				within = d.Name.Name
			}
			for _, x := range intentsIn(n, within) {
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
	}
	for _, dir := range []string{".", "../nlu"} { // the code that names requests
		if err := filepath.WalkDir(dir, read); err != nil {
			t.Fatal(err)
		}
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

// intentTables are the tables whose keys are names of requests.
var intentTables = []string{"replaces", "actions", "examples", "reportable", "InfoAsk"}

// intentsIn gives the texts that n uses as the name of a request. Two functions write them in their own way:
// Engine.Prior, with its helpers add and near, and Engine.question, which returns a question and a name.
func intentsIn(n ast.Node, within string) (l []*ast.BasicLit) {
	add := func(xs ...ast.Expr) {
		for _, x := range xs {
			if s, ok := x.(*ast.BasicLit); ok && s.Kind == token.STRING {
				l = append(l, s)
			}
		}
	}
	intent := func(x ast.Expr) bool {
		if s, ok := x.(*ast.SelectorExpr); ok {
			return s.Sel.Name == "Intent"
		}
		return named(x, "intent")
	}
	table := func(x ast.Expr) { // map[string]T{"taxi": ...} or []string{"taxi"}
		if c, ok := x.(*ast.CompositeLit); ok {
			for _, x := range c.Elts {
				if k, ok := x.(*ast.KeyValueExpr); ok {
					x = k.Key
				}
				add(x)
			}
		}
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
		case "add", "near":
			if within == "Prior" {
				add(n.Args...)
			}
		case "delete":
			if named(n.Args[0], "score") {
				add(n.Args[1])
			}
		case "oneOf":
			if intent(n.Args[0]) {
				add(n.Args[1:]...)
			}
		}
	case *ast.ReturnStmt:
		if within == "question" && len(n.Results) == 2 {
			add(n.Results[1])
		}
	case *ast.IndexExpr:
		if named(n.X, "score") || named(n.X, "prior") {
			add(n.Index)
		}
	case *ast.RangeStmt: // for in, t := range map[string]string{"taxi": ...}
		if named(n.Key, "in") || n.Value != nil && named(n.Value, "in") {
			table(n.X)
		}
	case *ast.ValueSpec: // var replaces = map[string]bool{"ifr": true...}
		if slices.Contains(intentTables, n.Names[0].Name) {
			table(lastValue(n))
		}
	}
	return
}

func named(x ast.Expr, name string) bool {
	i, ok := x.(*ast.Ident)
	return ok && i.Name == name
}

// A mistyped name is seen wherever the code may write one, and only there.
func TestIntentsIn(t *testing.T) {
	for code, want := range map[string]int{
		`func f() { _ = score["taxi"] }`:                                 1,
		`func f() { delete(score, "taxi") }`:                             1,
		`func f() { for in, t := range map[string]int{"taxi": 1} {} }`:   1,
		`func f() { for _, in := range []string{"taxi", "ready"} {} }`:   2,
		`func f() { switch q.Intent { case "taxi": } }`:                  1,
		`func f() { switch intent { case "taxi": } }`:                    1,
		`func f() { q.Intent = "taxi" }`:                                 1,
		`func f() { oneOf(q.Intent, "taxi", "ready") }`:                  2,
		`func Prior() { near("taxi"); add(0.1, "ready") }`:               2,
		`func question() { return "confirm taxi", "taxi" }`:              1,
		`func f() { return "confirm taxi", "taxi" }`:                     0,
		`func f() { near("Batumi"); add(0.1, "Batumi") }`:                0,
		`func f() { q.Norm = "taxi"; oneOf(p.LastKind, "taxi") }`:        0,
		`var reportable = map[string]bool{"taxi": true}`:                 1,
		`var placeNames = map[string]string{"batumi": "B AH T UW M IY"}`: 0,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "a.go", "package p\n"+code, 0)
		if err != nil {
			t.Fatal(err)
		}
		n, within := 0, strings.TrimSuffix(strings.Fields(code)[1], "()")
		ast.Inspect(file, func(x ast.Node) bool { n += len(intentsIn(x, within)); return true })
		if n != want {
			t.Errorf("%s: %d names, want %d", code, n, want)
		}
	}
}

func lastValue(v *ast.ValueSpec) ast.Expr {
	if len(v.Values) == 0 {
		return nil
	}
	return v.Values[len(v.Values)-1]
}
