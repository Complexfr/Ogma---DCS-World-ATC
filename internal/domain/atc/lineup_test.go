package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/testkit/simkit"
)

// Ready for line-up at the holding point, ready for departure once lined up.
func TestReadyWords(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.Hear("Batumi Ground, Colt 1-1, request taxi")
	r.Want("report ready for line-up")
	r.Last = ""
	r.Run(2)
	r.Hear("taxi to holding point Delta runway 31, will report ready for line up, Colt 1-1")
	if r.Last != "" {
		t.Errorf("readback: %q", r.Last)
	}
	for _, s := range []string{"ready for line-up", "ready for departure", "ready to line up"} { // both are still in use
		r = simkit.NewRig(t, "hold")
		r.Hear("Batumi Tower, Colt 1-1, " + s)
		r.Want("line up and wait")
		if strings.Contains(r.Last, "cleared") {
			t.Errorf("%s : %q", s, r.Last)
		}
		r.Last = ""
		r.Run(2)
		r.Hear("lining up and wait runway " + r.P.Rwy + ", Colt 1-1")
		if r.Last != "" {
			t.Errorf("readback: %q", r.Last)
		}
		for i := 0; i < 300 && !r.E.Aligned(r.P); i++ {
			r.Run(1)
		}
		r.Run(2)
		if r.Last != "" {
			t.Errorf("too early: %q", r.Last)
		}
		if h := r.E.Coach.Hint(r.P); !strings.Contains(h.Say, "ready for departure") {
			t.Errorf("prompted phrase: %+v", h)
		}
		r.Hear("Colt 1-1, ready for departure")
		r.Want("cleared for takeoff")
	}
	// Without a word from the pilot, the clearance comes in the end.
	r = simkit.NewRig(t, "hold")
	r.Hear("Batumi Tower, Colt 1-1, ready for line-up")
	for i := 0; i < 300 && !r.E.Aligned(r.P); i++ {
		r.Run(1)
	}
	r.Run(12)
	r.Want("cleared for takeoff")
	q := nlu.Parse(french.FromFrench("Colt 1-1, prêt à m'aligner"), "Colt 1-1", nil, geo.Batumi)
	if q.Intent != "lineup" && q.Intent != "ready" {
		t.Error(q.Intent)
	}
}
