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

// Two mods that Ogma does not know are both called "aircraft": that does not make a formation.
func TestUnknownWingman(t *testing.T) {
	r := simkit.NewRig(t, "far")
	o := r.E.Tr.Own
	r.P.Flight, o.Type = 2, "New jet"
	w := &traffic.Track{ID: "w", Type: "New jet", Pos: o.Pos.Add(geo.Vec{X: 200}), AltFt: o.AltFt, GS: o.GS, Trk: o.Trk, Seen: r.Now}
	r.E.Tr.Others["w"] = w
	if !r.E.Wingmen(r.P)["w"] {
		t.Error("wingman not recognised")
	}
	if w.Type = "Other jet"; r.E.Wingmen(r.P)["w"] {
		t.Error("another type taken for a wingman")
	}
	// On the runway, the tower does not wait for a stranger either.
	r = simkit.NewRig(t, "hold")
	o = r.E.Tr.Own
	o.Type, o.Pos = "New jet", geo.Batumi.From(r.P.Rwy, -100, 0)
	w.Type, w.Pos, w.GS, w.Ground = "New jet", o.Pos, 0, true
	if !r.E.Spacing.Beside(r.P, w, r.P.Rwy) {
		t.Error("companion on the runway not recognised")
	}
	if w.Type = "Other jet"; r.E.Spacing.Beside(r.P, w, r.P.Rwy) {
		t.Error("another type taken for a companion")
	}
}
