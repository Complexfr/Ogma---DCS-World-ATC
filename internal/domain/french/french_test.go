package french

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"ogma/assets"
	"ogma/internal/domain/phrase"
	"ogma/internal/testkit"
)

// Messages collected during all the tests: everything must be translated.
func TestFrenchCorpus(t *testing.T) {
	b, err := os.ReadFile(testkit.Path("testdata/messages.txt"))
	if err != nil {
		t.Fatal(err)
	}
	english := regexp.MustCompile(`(?i)\b(the|you|your|report|runway|cleared|miles?|feet|heading|turn|contact|north|east|not)\b`)
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		fr := ToFrench(l, "", func(s string) {
			if s != "Sukhoi" { // aircraft type
				t.Error("unknown:", s)
			}
		})
		if m := english.FindString(strings.ReplaceAll(strings.ToLower(fr), " contact ", "")); m != "" && m != "contact" {
			t.Errorf("%q in %q", m, fr)
		}
	}
}

// firstText gives the text an expression begins with, "" if it begins with a value.
func firstText(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.BinaryExpr:
			e = x.X
		case *ast.BasicLit:
			s, _ := strconv.Unquote(x.Value)
			return s
		default:
			return ""
		}
	}
}

// formats lists the texts of a file that ATC may say: what it gives to Say, Sprintf or pre,
// and what its functions return.
func formats(t *testing.T, file string) (l []string) {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	add := func(e ast.Expr) {
		if s := firstText(e); s != "" {
			l = append(l, s)
		}
	}
	ast.Inspect(f, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.CallExpr:
			if f, ok := x.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "Say" && len(x.Args) > 3 {
				add(x.Args[3])
			} else if ok && f.Sel.Name == "Sprintf" {
				add(x.Args[0])
			}
		case *ast.AssignStmt:
			switch v := x.Lhs[0].(type) {
			case *ast.Ident:
				if v.Name == "pre" {
					add(x.Rhs[0])
				}
			case *ast.SelectorExpr: // r.pre, p.Pre
				if strings.EqualFold(v.Sel.Name, "pre") {
					add(x.Rhs[0])
				}
			}
		case *ast.ReturnStmt:
			if len(x.Results) > 0 {
				add(x.Results[0])
			}
		}
		return true
	})
	return
}

// The formats written in the code are all translated, even those no test says.
func TestFrenchFormats(t *testing.T) {
	var files []string
	for _, x := range []string{"atc/*.go", "atc/*/*.go", "nlu/side.go", "nlu/procs.go", "nlu/local.go", "phrase/persona.go"} {
		l, _ := filepath.Glob(testkit.Path("internal/domain/" + x))
		files = append(files, l...)
	}
	partial := map[string]bool{}
	for _, x := range notWhole {
		partial[x] = true
	}
	seen, said := map[string]bool{}, 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		for _, m := range formats(t, f) {
			said++
			for _, x := range strings.Split(strings.Trim(m, "., "), ", ") {
				if key := strings.Trim(strings.ReplaceAll(x, "%s", ""), ", "); !translated(x) && len(x) > 3 && !partial[key] && !seen[x] {
					seen[x] = true
					t.Errorf("%s : %q", f, key)
				}
			}
		}
	}
	if said < 600 { // the files have moved: read them where they are
		t.Errorf("only %d formats read", said)
	}
}

// translated tells whether a part of a sentence is known in French, whatever its values.
func translated(x string) bool {
	if strings.HasPrefix(x, "wingm%sn") { // wingman, wingmen
		return true
	}
	for _, v := range []string{"31", "north", "Batumi", "4 miles", "3000 feet", "V F R", "right", ""} {
		y := strings.NewReplacer("%s", v, "%d", "31", "%03d", "031", "%04d", "4321", "%.1f", "3.1", "%02d", "31", "%.0f", "31", "%.2f", "29.92").Replace(x)
		y = strings.Join(strings.Fields(y), " ")
		if _, good := frPart(y); good || y == "" || y == v {
			return true
		}
	}
	return false
}

// notWhole are the formats that are not translated alone.
var notWhole = []string{
	// Completed in the code, seen whole in messages.txt.
	"turn right heading", "turn left heading", "continue heading", "vacate via", "vacate", "when ready", "information", "I L S not available runway", "I L S", "frequency",
	"you are at the", "departing", "-hand circuit runway", "runway", "enter the control zone via", "the field is at your", "after departure turn  heading", "turn  heading",
	"zone%d", "cleared to", "contact", "flank", "beam", "drag", "group", "target", "case recovery", "case  recovery", "no published  for runway", "marshal on the  radial",
	"holding point", "squawk", "bird condition", "flight level", "%d hectopascals", "when vacated",
	// Texts of the window, already in French.
	"cap", "%.0f NM", "Impact à %d m de l'objectif ()", "à %d h", "le meilleur à %d m de l'objectif ()", "%d m en moyenne", "aucun porte-avions visible dans cette mission",
	"aucun contrôle en route sur ce théâtre", "tu émets sur", "aucune station sur", "encore %d min", "COMM%d", "le canal %d ()", "de la radio %d",
	// Said or written by the pilot, or read as a setting.
	"radio %d channel %d", "channel %d", "transition %d ft / FL %03d", "Transition altitude", "Transition level", "%.3f", "%02d:%02d", "%02s:", "%d ft", "inhg", "mmhg",
	"Marshal", "inbound for recovery", "established angels %d", "Enfield 1-1",
	// Names of the moments of a flight, in the talk between aircraft.
	"final", "clear", "ready", "taxi", "landed", "roll", "away", "around", "wait", "pattern", "inbound",
	// Followed by a value that the translation needs.
	"no  at", "circling to runway", "airfield colour", "revised slot", "slot", "authenticate", "vector", "climb", "next group", "raid as", "safe route to", "no safe route to", "expect runway", "join", "straight-in approach", "hold short runway",
}

// Every confirmation request is said entirely in French.
func TestFrenchConfirm(t *testing.T) {
	for in, s := range phrase.RequestText {
		if y, _ := frPart("confirm " + s); testkit.Leftover.MatchString(y) || strings.Contains(y, s) && len(s) > 7 {
			t.Errorf("%s : %s", in, y)
		}
	}
}

// The header of the table holds the separator too: it is not a translation rule.
func TestFrenchHeader(t *testing.T) {
	if !strings.HasPrefix(assets.French, "// ATC messages, English | French") {
		t.Fatal("header changed: adapt this test")
	}
	if s, ok := frPart("1 ATC messages, English"); ok {
		t.Errorf("header taken for a rule: %q", s)
	}
	if s, ok := frPart("// ATC messages, English"); ok {
		t.Errorf("header taken for a rule: %q", s)
	}
}
