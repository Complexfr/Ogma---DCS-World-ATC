package atc

import (
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

func TestRepair(t *testing.T) {
	for _, c := range []struct{ text, phase, intent string }{
		{"Colton one, don't mean the runway one three", model.PhPattern, "downwind"},
		{"Colt one one Hanway vacated", model.PhRollout, "vacated"},
		{"Colt one one, are born", model.PhDep, "airborne"},
	} {
		e := New(geo.Batumi)
		p := e.Pilot("own", "Colt 1-1")
		p.Phase, p.Rwy = c.phase, "13"
		if q := nlu.Parse(c.text, "Colt 1-1", e.Prior(p), geo.Batumi); q.Intent != c.intent || q.Score < 0.55 {
			t.Errorf("%q -> %s %.2f [%s]", c.text, q.Intent, q.Score, q.Norm)
		}
	}
}
