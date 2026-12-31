package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Replays a pilot's log of misunderstood phrases.
func TestReplayMisses(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("OGMA_MISSED"))
	if err != nil {
		t.Skip("no log")
	}
	f := fieldNamed("Caucase", "Batumi")
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var x struct{ Entendu, Phase string }
		json.Unmarshal([]byte(l), &x)
		e := newEngine(f)
		p := e.Pilot("own", "Colt 1-1")
		p.Phase, p.Rwy = x.Phase, "13"
		a, q := parseText(x.Entendu, "Colt 1-1", e.prior(p), f), parse(x.Entendu, "Colt 1-1", e.prior(p), f)
		t.Logf("%-8s %-75q text: %s %.2f  sound: %s %.2f [%s]", x.Phase, x.Entendu, a.Intent, a.Score, q.Intent, q.Score, q.Norm)
	}
}
