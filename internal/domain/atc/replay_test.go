package atc

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Replays a pilot's log of misunderstood phrases.
func TestReplayMisses(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("OGMA_MISSED"))
	if err != nil {
		t.Skip("no log")
	}
	f := geo.FieldNamed("Caucase", "Batumi")
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var x struct{ Entendu, Phase string }
		json.Unmarshal([]byte(l), &x)
		e := New(f)
		p := e.Pilot("own", "Colt 1-1")
		p.Phase, p.Rwy = x.Phase, "13"
		a, q := nlu.ParseText(x.Entendu, "Colt 1-1", e.Prior(p), f), nlu.Parse(x.Entendu, "Colt 1-1", e.Prior(p), f)
		t.Logf("%-8s %-75q text: %s %.2f  sound: %s %.2f [%s]", x.Phase, x.Entendu, a.Intent, a.Score, q.Intent, q.Score, q.Norm)
	}
}
