package main

import (
	"strings"
	"testing"
)

// Ready for line-up at the holding point, ready for departure once lined up.
func TestReadyWords(t *testing.T) {
	r := newRig(t, "parking")
	r.hear("Batumi Ground, Colt 1-1, request taxi")
	r.want("report ready for line-up")
	r.last = ""
	r.run(2)
	r.hear("taxi to holding point Delta runway 31, will report ready for line up, Colt 1-1")
	if r.last != "" {
		t.Errorf("readback: %q", r.last)
	}
	for _, s := range []string{"ready for line-up", "ready for departure", "ready to line up"} { // both are still in use
		r = newRig(t, "hold")
		r.hear("Batumi Tower, Colt 1-1, " + s)
		r.want("line up and wait")
		if strings.Contains(r.last, "cleared") {
			t.Errorf("%s : %q", s, r.last)
		}
		r.last = ""
		r.run(2)
		r.hear("lining up and wait runway " + r.p.Rwy + ", Colt 1-1")
		if r.last != "" {
			t.Errorf("readback: %q", r.last)
		}
		for i := 0; i < 300 && !r.e.aligned(r.p); i++ {
			r.run(1)
		}
		r.run(2)
		if r.last != "" {
			t.Errorf("too early: %q", r.last)
		}
		if h := r.e.Hint(r.p); !strings.Contains(h.Say, "ready for departure") {
			t.Errorf("prompted phrase: %+v", h)
		}
		r.hear("Colt 1-1, ready for departure")
		r.want("cleared for takeoff")
	}
	// Without a word from the pilot, the clearance comes in the end.
	r = newRig(t, "hold")
	r.hear("Batumi Tower, Colt 1-1, ready for line-up")
	for i := 0; i < 300 && !r.e.aligned(r.p); i++ {
		r.run(1)
	}
	r.run(12)
	r.want("cleared for takeoff")
	q := parse(fromFrench("Colt 1-1, prêt à m'aligner"), "Colt 1-1", nil, batumi)
	if q.Intent != "lineup" && q.Intent != "ready" {
		t.Error(q.Intent)
	}
}
