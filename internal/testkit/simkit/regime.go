package simkit

import (
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
)

// Route talks to an en-route unit of the active airfield's region.
func (r *Rig) Route(svc, s string) {
	r.T.Helper()
	r.on(geo.ZoneOf[r.E.F].Freqs(svc)[0], s)
}

func (r *Rig) on(f float64, s string) {
	r.T.Helper()
	println("  PILOTE", s)
	r.Last = ""
	if m := r.E.Receive(r.P, s, []float64{f}); m != "" {
		r.T.Errorf("%q on %.3f: %s", s, f, m)
	}
	r.P = r.E.Pilot("own", "Colt 1-1")
}

// Crowd puts n aircraft around the pilot, 15 nautical miles away.
func (r *Rig) Crowd(n int) {
	o := r.E.Tr.Own
	for i := 0; i < n; i++ {
		p := o.Pos.Add(geo.DirVec(float64(i * 360 / n)).Mul(15 * geo.Nm))
		x := r.S.Npc("F-16C_50", p, 18000, 300)
		x.Hdg, x.Loop = float64(i*360/n), true
		x.Q = []sim.Wp{{P: p.Add(geo.DirVec(x.Hdg).Mul(200 * geo.Nm)), Alt: 18000, Spd: 300, Tag: ""}}
	}
	r.Run(3)
}
