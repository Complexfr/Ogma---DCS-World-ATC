package french

import (
	"os"
	"path/filepath"
	"regexp"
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

// The formats written in the code are all translated, even those no test says.
func TestFrenchFormats(t *testing.T) {
	files, _ := filepath.Glob(testkit.Path("internal/domain/*/*.go"))
	re := regexp.MustCompile(`(?:e\.say\(p, [^,]+, [^,]+, |pre \+?= |return |Sprintf\()"((?:[^"\\]|\\.)+)"`)
	// Sentence beginnings completed in the code, seen whole in messages.txt.
	partial := map[string]bool{}
	for _, x := range strings.Split("turn right heading|turn left heading|continue heading|vacate via|vacate|when ready|information|I L S not available runway|I L S|frequency|you are at the|departing|-hand circuit runway|runway|enter the control zone via|the field is at your|after departure turn  heading|turn  heading|wingm31n 2 miles in trail|zone%d|cleared to|contact", "|") {
		partial[x] = true
	}
	for _, x := range []string{"flank", "beam", "drag", "group", "target", "case recovery", "case  recovery", "no published  for runway", "cap", "%.0f NM", "Impact à %d m de l'objectif ()", "à %d h", "le meilleur à %d m de l'objectif ()", "%d m en moyenne", "aucun porte-avions visible dans cette mission", "marshal on the  radial"} {
		partial[x] = true
	}
	partial["holding point"], partial["squawk"] = true, true // followed by the code
	partial["bird condition"], partial["flight level"] = true, true
	partial["%d hectopascals"], partial["when vacated"] = true, true
	seen := map[string]bool{}
	for _, f := range files {
		switch filepath.Base(f) {
		case "atc.go", "ifr.go", "regime.go", "guard.go", "flight.go", "relief.go", "wake.go", "taxi.go", "plan.go", "strips.go", "helo.go", "nofly.go", "atis.go", "persona.go", "procs.go", "awacs.go", "side.go", "carrier.go", "lso.go", "ops.go", "score.go", "mission.go", "local.go":
		default:
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			for _, x := range strings.Split(strings.Trim(m[1], "., "), ", ") {
				ok := false
				for _, v := range []string{"31", "north", "Batumi", "4 miles", "3000 feet", "V F R", "right", ""} {
					y := strings.NewReplacer("%s", v, "%d", "31", "%03d", "031", "%04d", "4321", "%.1f", "3.1", "%02d", "31", "%.0f", "31", "%.2f", "29.92").Replace(x)
					y = strings.Join(strings.Fields(y), " ")
					if _, good := frPart(y); good || y == "" || y == v {
						ok = true
					}
				}
				if strings.HasPrefix(x, "wingm%sn") { // wingman, wingmen
					continue
				}
				if !ok && len(x) > 3 && !partial[strings.Trim(strings.ReplaceAll(x, "%s", ""), ", ")] && !seen[x] {
					seen[x] = true
					t.Errorf("%s : %q", f, x)
				}
			}
		}
	}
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
