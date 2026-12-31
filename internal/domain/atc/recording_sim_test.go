package atc_test

import (
	"testing"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit/simkit"
)

// Three Su-25s take off one behind the other. ATC must not alert the leader about
// their own wingmen during the join-up.
func TestTrailDeparture(t *testing.T) {
	r := simkit.NewRig(t, "far")
	o := r.E.Tr.Own
	r.P.Flight = 2
	o.GndAt = r.Now.Add(-2 * time.Minute)
	w := &traffic.Track{ID: "w", Type: o.Type, Pos: o.Pos.Sub(geo.DirVec(o.Trk).Mul(2.5 * geo.Nm)), AltFt: o.AltFt, GS: o.GS + 60, Trk: o.Trk, Seen: r.Now, GndAt: r.Now.Add(-100 * time.Second)}
	r.E.Tr.Others["w"] = w
	if !r.E.Wingmen(r.P)["w"] {
		t.Error("joining wingman not recognised")
	}
	w.GndAt = r.Now.Add(-20 * time.Minute)
	if r.E.Wingmen(r.P)["w"] {
		t.Error("unrelated aircraft taken for a wingman")
	}
}
