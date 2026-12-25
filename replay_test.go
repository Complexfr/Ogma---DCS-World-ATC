package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Rejoue le journal des phrases incomprises d'un pilote.
func TestReplayMisses(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("OGMA_LOUPES"))
	if err != nil {
		t.Skip("pas de journal")
	}
	f := fieldNamed("Caucase", "Batumi")
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var x struct{ Entendu, Phase string }
		json.Unmarshal([]byte(l), &x)
		e := newEngine(f)
		p := e.Pilot("own", "Colt 1-1")
		p.Phase, p.Rwy = x.Phase, "13"
		a, q := parseText(x.Entendu, "Colt 1-1", e.prior(p), f), parse(x.Entendu, "Colt 1-1", e.prior(p), f)
		t.Logf("%-8s %-75q texte: %s %.2f  son: %s %.2f [%s]", x.Phase, x.Entendu, a.Intent, a.Score, q.Intent, q.Score, q.Norm)
	}
}
