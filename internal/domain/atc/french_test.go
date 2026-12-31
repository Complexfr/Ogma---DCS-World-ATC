package atc

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/testkit"
)

// Common French phrases: the right intent, and English unchanged.
func TestFrenchIn(t *testing.T) {
	frenchFile(t, testkit.Path("testdata/french.txt"), 1)
	frenchFile(t, testkit.Path("testdata/french-control.txt"), 0.8)
	for _, l := range testkit.LoadCases(t) {
		if got := french.FromFrench(l.Text); got != l.Text {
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
		e := New(geo.Batumi)
		p := e.Pilot("own", "Colt 1-1")
		p.Phase = c[0]
		en := french.FromFrench(c[4])
		q := nlu.Parse(en, "Colt 1-1", e.Prior(p), geo.Batumi)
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

func TestFrenchReadback(t *testing.T) {
	b, _ := os.ReadFile(testkit.Path("testdata/messages.txt"))
	n, bad := 0, 0
	seen := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		en := model.ReadbackText(l)
		if en == "" || seen[en] {
			continue
		}
		seen[en] = true
		fr := french.FrSay(en+", Colt 1-1", "Colt 1-1")
		for _, ph := range []string{model.PhTaxi, model.PhInbound, model.PhCleared} {
			e := New(geo.Batumi)
			p := e.Pilot("own", "Colt 1-1")
			p.Phase = ph
			x, y := nlu.Parse(en+", Colt 1-1", "Colt 1-1", e.Prior(p), geo.Batumi), nlu.Parse(french.FromFrench(fr), "Colt 1-1", e.Prior(p), geo.Batumi)
			n++
			if x.Intent != y.Intent && x.Score >= 0.55 || x.Runway != y.Runway {
				bad++
				t.Logf("%s\n  %s\n  %s\n  %s %s / %s %s", en, fr, french.FromFrench(fr), x.Intent, x.Runway, y.Intent, y.Runway)
			}
		}
	}
	t.Log(bad, "mismatches out of", n)
	if bad*20 > n {
		t.Error("too many mismatches")
	}
}
