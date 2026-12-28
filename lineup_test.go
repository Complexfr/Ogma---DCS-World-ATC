package main

import (
	"strings"
	"testing"
)

// Prêt à s'aligner au point d'arrêt, prêt au départ une fois aligné.
func TestReadyWords(t *testing.T) {
	r := newRig(t, "parking")
	r.hear("Batumi Ground, Colt 1-1, request taxi")
	r.want("report ready for line-up")
	r.last = ""
	r.run(2)
	r.hear("taxi to holding point Delta runway 31, will report ready for line up, Colt 1-1")
	if r.last != "" {
		t.Errorf("collationnement : %q", r.last)
	}
	for _, s := range []string{"ready for line-up", "ready for departure", "ready to line up"} { // les deux se disent encore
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
			t.Errorf("collationnement : %q", r.last)
		}
		for i := 0; i < 300 && !r.e.aligned(r.p); i++ {
			r.run(1)
		}
		r.run(2)
		if r.last != "" {
			t.Errorf("trop tôt : %q", r.last)
		}
		if h := r.e.Hint(r.p); !strings.Contains(h.Say, "ready for departure") {
			t.Errorf("phrase soufflée : %+v", h)
		}
		r.hear("Colt 1-1, ready for departure")
		r.want("cleared for takeoff")
	}
	// Sans rien dire, l'autorisation finit par venir.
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
