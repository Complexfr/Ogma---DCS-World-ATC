package atc_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit/simkit"
)

// fly sets up a session at a given airfield and runway.
func fly(t *testing.T, f *geo.Airfield, rwy, place string) *simkit.Rig {
	r := &simkit.Rig{T: t, E: atc.New(f), S: sim.New(f), Now: time.Unix(1e9, 0)}
	r.E.Now = func() time.Time { return r.Now }
	r.E.Out = func(p *model.Pilot, s string) { r.Last = s; r.Out = append(r.Out, s) }
	r.E.Force = rwy
	r.S.Place(place)
	r.P = r.E.Pilot("own", "Colt 1-1")
	r.Run(3)
	return r
}

// Departure and arrival through every point, on both runways of every detailed airfield.
func TestEveryCaucasusField(t *testing.T) {
	for _, f := range geo.Fields {
		if f.Map != "Caucase" {
			continue
		}
		for _, rwy := range []string{f.RwyA, f.RwyB} {
			t.Run(f.Name+" "+rwy, func(t *testing.T) {
				r := fly(t, f, rwy, "parking")
				r.Hear(f.Name + " Tower, Colt 1-1, request taxi")
				r.Want("holding point")
				r.Want("runway " + rwy)
				r.Run(10)
				r.Until(400, "stop", func() bool { return r.Stopped() && len(r.S.Own.Q) == 0 })
				if r.E.Tr.Own.OnRunway(f) {
					t.Error("holding point on the runway")
				}
				r.Hear("Colt 1-1 ready for departure")
				r.Cleared()
				r.Until(400, "envol", func() bool { return r.P.Phase == model.PhDep })
				for _, pt := range f.Points {
					if !f.Allowed(pt, rwy) {
						continue
					}
					r := fly(t, f, rwy, "inbound")
					// 6 miles beyond the point, seen from the airfield.
					u := pt.Pos.Sub(f.Center())
					r.S.Own.Pos = pt.Pos.Add(u.Mul(6 * geo.Nm / u.Len()))
					r.S.Own.Q = []sim.Wp{{P: pt.Pos.Add(u.Mul(5 * geo.Nm / u.Len())), Alt: 1500, Spd: 200, Tag: "hold"}}
					r.Run(4)
					r.Hear(f.Name + " Tower, Colt 1-1, inbound for landing via point " + pt.Name)
					r.Want("via point " + pt.Name)
					r.Until(400, "point "+pt.Name, func() bool { return r.E.Tr.Own.Pos.Sub(pt.Pos).Len() < 1.2*geo.Nm })
					r.Hear("Colt 1-1, point " + pt.Name)
					if strings.Contains(r.Last, "via point") || !strings.Contains(r.Last, "runway "+rwy) {
						t.Errorf("at point %s: %q", pt.Name, r.Last)
					}
					r.Until(900, "clairance depuis "+pt.Name, r.Said("cleared to land"))
					r.Until(300, "dégagement", r.Said("report runway vacated"))
				}
			})
		}
	}
}

func TestSwitchField(t *testing.T) {
	r := fly(t, geo.Batumi, "", "inbound")
	lat, lon := geo.Batumi.Geo(r.E.Tr.Own.Pos)
	r.Hear("Kobuleti Tower, Colt 1-1, inbound for landing")
	r.Want("Kobuleti Tower")
	if r.E.F.Name != "Kobuleti" {
		t.Fatal(r.E.F.Name)
	}
	if a, b := r.E.F.Geo(r.E.Tr.Own.Pos); math.Abs(a-lat) > 0.002 || math.Abs(b-lon) > 0.002 {
		t.Error("position shifted", a-lat, b-lon)
	}
	r.Hear("Colt 1-1 request vectors runway 25")
	r.Want("unable vectors")
	// Automatic tracking of the nearest airfield, without radio contact.
	e := atc.New(geo.Batumi)
	e.Pilot("own", "Colt 1-1")
	k := geo.FieldNamed("Caucase", "Kutaisi")
	e.Tr.SetOwn(traffic.Obs{Lat: k.Lat, Lon: k.Lon, AltM: 50, AGLm: 1}, time.Now())
	if !e.Vectors.Follow() || e.F != k {
		t.Error("nearest airfield not tracked:", e.F.Name)
	}
}

// A clearance already given is not repeated in full.
func TestShortAnswers(t *testing.T) {
	r := simkit.NewRig(t, "downwind")
	r.Hear("downwind runway 13")
	r.Until(200, "finale", r.Leg("final"))
	r.Hear("Colt 1-1 final")
	r.Want("cleared to land")
	r.Hear("Colt one one gear down")
	if r.Last != "" {
		t.Error("needless answer:", r.Last)
	}
	r.Run(27)
	r.Hear("Colt one one landing runway one three")
	if strings.Contains(r.Last, "wind") {
		t.Error("clearance repeated:", r.Last)
	}
}
