package atc

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

func TestLearnCall(t *testing.T) {
	for in, want := range map[string]string{
		"Batumi Tower, Viper two one, request taxi": "Viper 2-1", "Enfield 1 1 ready": "Enfield 1-1", "runway one three": "", "Uzi 3, airborne": "Uzi 3",
	} {
		if g := desk.LearnCall(in); g != want {
			t.Errorf("%q : %q", in, g)
		}
	}
}

// Two players at the same airfield: ATC gives the runway to only one of them.
func TestTwoPilots(t *testing.T) {
	now := time.Now()
	mk := func(name string) (*Engine, *model.Pilot, *string) {
		e := New(geo.Batumi)
		e.Now = func() time.Time { return now }
		out := new(string)
		e.Out = func(_ *model.Pilot, s string) { *out = s }
		return e, e.Pilot("own", name), out
	}
	a, pa, oa := mk("Viper 1-1")
	b, pb, ob := mk("Colt 1-1")
	a.Peers = []*desk.State{a.State, b.State}
	b.Peers = a.Peers
	put := func(own, other *Engine, id string, v geo.Vec, alt, agl float64) {
		lat, lon := geo.Batumi.Geo(v)
		o := traffic.Obs{ID: id, Pilot: id, Type: "FA-18C_hornet", Lat: lat, Lon: lon, AltM: alt, AGLm: agl}
		own.Tr.SetOwn(o, now)
		other.Tr.Put(o, now)
	}
	rwy := geo.Batumi.DepCalm
	for range 4 {
		now = now.Add(time.Second)
		put(a, b, "xA", geo.Batumi.HoldPos(rwy), 10, 1)
		put(b, a, "xB", geo.Batumi.HoldPos(rwy).Add(geo.Vec{X: 0, Y: 60}), 10, 1)
	}
	pa.Phase, pb.Phase = model.PhHold, model.PhHold
	a.Hear(pa, "Batumi Tower, Viper 1-1, ready for immediate departure")
	b.Hear(pb, "Batumi Tower, Colt 1-1, ready for departure")
	if !strings.Contains(*oa, "cleared for takeoff") || !strings.Contains(*ob, "hold short") {
		t.Fatalf("%q / %q", *oa, *ob)
	}
}
