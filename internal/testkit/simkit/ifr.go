package simkit

import (
	"ogma/internal/domain/atc/model"
)

func (r *Rig) Tuned(svc, s string) {
	r.T.Helper()
	if m := r.E.Receive(r.P, s, []float64{r.E.F.Freqs(svc)[0]}); m != "" {
		r.T.Errorf("%q on %s: %s", s, svc, m)
	}
	r.P = r.E.Pilot("own", "Colt 1-1")
}

func (r *Rig) Stopped2() bool { return r.E.Tr.Own.Ground && r.P.Phase == model.PhRollout }
