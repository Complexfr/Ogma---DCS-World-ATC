package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Messages collected during all the tests: everything must be translated.
func TestFrenchCorpus(t *testing.T) {
	b, err := os.ReadFile("testdata/messages.txt")
	if err != nil {
		t.Fatal(err)
	}
	english := regexp.MustCompile(`(?i)\b(the|you|your|report|runway|cleared|miles?|feet|heading|turn|contact|north|east|not)\b`)
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		fr := toFrench(l, "", func(s string) {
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
	files, _ := filepath.Glob("*.go")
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
		switch f {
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

// Common French phrases: the right intent, and English unchanged.
func TestFrenchIn(t *testing.T) {
	frenchFile(t, "testdata/french.txt", 1)
	frenchFile(t, "testdata/french-control.txt", 0.8)
	for _, l := range loadCases(t) {
		if got := fromFrench(l.Text); got != l.Text {
			t.Errorf("English changed: %q -> %q", l.Text, got)
		}
	}
}

// frenchFile checks that at least this share of the phrases is understood.
func frenchFile(t *testing.T, name string, want float64) {
	b, _ := os.ReadFile(name)
	n, bad := 0, 0
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		c := strings.Split(l, "|")
		if l[0] == '#' || len(c) != 5 {
			continue
		}
		e := newEngine(batumi)
		p := e.Pilot("own", "Colt 1-1")
		p.Phase = c[0]
		en := fromFrench(c[4])
		q := parse(en, "Colt 1-1", e.prior(p), batumi)
		n++
		if !slices.Contains(strings.Split(c[1], "/"), q.Intent) || c[2] != "" && q.Runway != c[2] || q.Score < 0.55 {
			bad++
			t.Logf("%s\n   %q: %s %.2f runway %q", l, en, q.Intent, q.Score, q.Runway)
		}
	}
	t.Log(name, n-bad, "of", n)
	if float64(n-bad) < want*float64(n) {
		t.Error("too many phrases not understood")
	}
}

// The readback prompted in French is understood like the English one.
func TestFrenchProcedures(t *testing.T) {
	r := newRig(t, "inbound")
	r.e.French = true
	for in, want := range map[string]string{
		"Batoumi tour, Colt 1-1, munition coincée, demande approche directe": "munition coincée",
		"Colt 1-1, demande prise de brin":                                    "brin d'entrée de piste",
		"Colt 1-1, turbulence forte à 5000 pieds":                            "turbulence forte à",
		"Colt 1-1, vol d'oiseaux près de la piste":                           "risque aviaire modéré",
		"Colt 1-1, freinage mauvais":                                         "freinage mauvais",
		"Colt 1-1, demande arrivée sans radio":                               "arrivée sans radio approuvée",
	} {
		r.p.Phase, r.p.Nordo = phPattern, false
		r.run(30)
		r.hear(fromFrench(in))
		r.want(want)
	}
	if s := r.e.french("atis", r.e.atisText(), ""); strings.Contains(s, "report") || strings.Contains(s, "bird") {
		t.Error(s)
	}
}

func TestFrenchReadback(t *testing.T) {
	b, _ := os.ReadFile("testdata/messages.txt")
	n, bad := 0, 0
	seen := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		en := readbackText(l)
		if en == "" || seen[en] {
			continue
		}
		seen[en] = true
		fr := frSay(en+", Colt 1-1", "Colt 1-1")
		for _, ph := range []string{phTaxi, phInbound, phCleared} {
			e := newEngine(batumi)
			p := e.Pilot("own", "Colt 1-1")
			p.Phase = ph
			x, y := parse(en+", Colt 1-1", "Colt 1-1", e.prior(p), batumi), parse(fromFrench(fr), "Colt 1-1", e.prior(p), batumi)
			n++
			if x.Intent != y.Intent && x.Score >= 0.55 || x.Runway != y.Runway {
				bad++
				t.Logf("%s\n  %s\n  %s\n  %s %s / %s %s", en, fr, fromFrench(fr), x.Intent, x.Runway, y.Intent, y.Runway)
			}
		}
	}
	t.Log(bad, "mismatches out of", n)
	if bad*20 > n {
		t.Error("too many mismatches")
	}
}

// Every confirmation request is said entirely in French.
func TestFrenchConfirm(t *testing.T) {
	for in, s := range requestText {
		if y, _ := frPart("confirm " + s); leftover.MatchString(y) || strings.Contains(y, s) && len(s) > 7 {
			t.Errorf("%s : %s", in, y)
		}
	}
}

// The header of the table holds the separator too: it is not a translation rule.
func TestFrenchHeader(t *testing.T) {
	if !strings.HasPrefix(frTable, "// ATC messages, English | French") {
		t.Fatal("header changed: adapt this test")
	}
	if s, ok := frPart("1 ATC messages, English"); ok {
		t.Errorf("header taken for a rule: %q", s)
	}
	if s, ok := frPart("// ATC messages, English"); ok {
		t.Errorf("header taken for a rule: %q", s)
	}
}
