package atc_test

import (
	"fmt"
	"strings"
	"testing"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/traffic"
)

// Cologne, runway 14L from parking: 07/25 is in between.
func crossRig(t *testing.T) (*flight, *geo.Airfield) {
	f := geo.FieldNamed("Allemagne", "Cologne")
	r := newFlight(f, f.StripOf("14L"))
	r.T = t
	r.Run(3)
	r.hear("cologne ground, colt 1 1, request taxi runway 14 left")
	if !strings.Contains(r.Last, "hold short runway") {
		t.Fatal(r.Last)
	}
	return r, f
}

func TestCrossing(t *testing.T) {
	// Clear: crossing cleared on its own, only once.
	r, _ := crossRig(t)
	r.hear("taxi holding point alpha runway 14 left, hold short runway 07, colt 1 1")
	if r.Last != "" {
		t.Error("readback:", r.Last)
	}
	if !r.wait(1200, func() bool { return strings.Contains(r.Last, "cross runway") }) {
		t.Fatal("never cleared", r.log)
	}
	rw := r.P.Cross[0].End
	if !strings.Contains(r.Out[0], "hold short runway "+rw) || !strings.Contains(r.Last, "cross runway "+rw) {
		t.Error("runway name changed along the way:", r.Out[0], r.Last)
	}
	r.hear("cross runway " + strings.TrimPrefix(rw, "0") + ", colt 1 1")
	if r.Last != "" {
		t.Error("readback of the clearance:", r.Last)
	}
	r.Run(240)
	r.hear("cologne tower, colt 1 1, ready for departure")
	if !strings.Contains(r.Last, "line up and wait") && !strings.Contains(r.Last, "cleared for takeoff") {
		t.Error(r.Last)
	}

	// "ready" before having crossed: the crossing first.
	r, _ = crossRig(t)
	r.hear("cologne tower, colt 1 1, ready for departure")
	if !strings.Contains(r.Last, "cross runway") || strings.Contains(r.Last, "line up") {
		t.Error(r.Last)
	}

	// An aircraft on short final to the other runway: wait, then cross.
	r, _ = crossRig(t)
	x := r.P.Cross[0].Strip
	d := 2.9 * geo.Nm
	land := func() { // it moves at 70 m/s, then starts over
		if d -= 70.0 / 4; d < 0.5*geo.Nm {
			d = 2.9 * geo.Nm
			delete(r.E.Tr.Others, "x")
		}
		la, lo := x.Geo(x.From(x.RwyA, d, 0))
		r.E.Tr.Put(traffic.Obs{ID: "x", Type: "C-130", Lat: la, Lon: lo, AltM: x.ElevFt*geo.Ft + d*0.05, AGLm: d * 0.05, Side: "Allies"}, r.Now)
	}
	if !r.wait(1200, func() bool { land(); return strings.Contains(r.Last, "traffic") }) {
		t.Fatal("traffic ignored: ", strings.Join(r.log, "\n"))
	}
	if strings.Contains(strings.Join(r.Out, "\n"), "cross runway") {
		t.Error("crossing in front of an aircraft on final")
	}
}

// twice: from the east of Balad to runway 30, the taxiways cross 14/32 at one end, then at the
// other, more than 3 km away.
func twice(t *testing.T) *flight {
	f := geo.FieldNamed("Irak", "Balad")
	r := newFlight(f, f.StripOf("30"))
	r.T = t
	o := f.StripOf("14")
	from := geo.DirVec(o.Course).Mul(258).Add(geo.DirVec(o.Course + 90).Mul(1191))
	r.S.Own.Pos = r.S.F.Local(o.Geo(from))
	r.Run(3)
	r.hear("balad ground, colt 1 1, request taxi runway 30")
	if !strings.Contains(r.Last, "hold short runway 14") || len(r.P.Cross) != 2 {
		t.Fatal(r.Last, len(r.P.Cross))
	}
	return r
}

// says waits for a message and gives the distance to the crossing that comes next.
func (r *flight) says(s string) float64 {
	r.T.Helper()
	if !r.wait(1200, func() bool { return strings.Contains(r.Last, s) }) {
		r.T.Fatalf("never %q\n%s", s, strings.Join(r.log, "\n"))
	}
	return r.E.Tr.Own.Pos.Sub(r.P.Cross[0].In).Len()
}

// The second clearance was given at the first crossing, or never.
func TestCrossingTwice(t *testing.T) {
	r := twice(t)
	near := config.Taxi.CrossNear
	if m := r.says("cross runway 14"); m > near {
		t.Errorf("14 cleared %.0f m before", m)
	}
	if m := r.says("hold short runway 32"); m < 10*near {
		t.Errorf("the first crossing ends %.0f m before the second", m)
	}
	r.hear("cross runway 14, colt 1 1") // a late readback is not a request for the next one
	if strings.Contains(r.Last, "cross runway") || r.P.Crossed {
		t.Error("readback:", r.Last)
	}
	if m := r.says("cross runway 32"); m > near {
		t.Errorf("32 cleared %.0f m before", m)
	}
	if !r.wait(600, func() bool { return len(r.P.Cross) == 0 }) {
		t.Error("never behind", r.P.Cross)
	}
}

// Traffic that comes after the first crossing stops the second one, even cleared in advance.
func TestCrossingTwiceBusy(t *testing.T) {
	for _, early := range []bool{false, true} {
		r := twice(t)
		r.says("hold short runway 32")
		if early {
			r.hear("balad ground, colt 1 1, request cross runway 32")
			if !r.P.Crossed {
				t.Fatal(r.Last)
			}
		}
		x := r.P.Cross[0].Strip
		r.Last = ""
		for range 4 * 600 {
			la, lo := x.Geo(x.From("32", 2*geo.Nm, 0))
			r.E.Tr.Put(traffic.Obs{ID: "x", Type: "C-130", Lat: la, Lon: lo, AltM: x.ElevFt*geo.Ft + 185, AGLm: 185, Side: "Allies", Hdg: x.RwyHdg("32")}, r.Now)
			r.Step()
			if strings.Contains(r.Last, "cross runway") {
				t.Fatalf("early %v: crossing in front of an aircraft on final\n%s", early, strings.Join(r.log, "\n"))
			}
		}
		if !strings.Contains(strings.Join(r.Out, "\n"), "hold short runway 32, traffic") {
			t.Errorf("early %v: not told\n%s", early, strings.Join(r.log, "\n"))
		}
	}
}

// Off the route, the new one has its own crossings: those already behind are forgotten.
func TestCrossingStrayed(t *testing.T) {
	r := twice(t)
	o := geo.FieldNamed("Irak", "Balad").StripOf("14")
	r.Run(30)
	r.S.Own.Pos = r.S.F.Local(o.Geo(o.From("14", -2000, -500)))
	r.S.Own.Q = []sim.Wp{{P: r.S.Own.Pos.Add(geo.DirVec(o.Course).Mul(500)), Spd: 15}}
	r.says("off your taxi route")
	if len(r.P.Cross) != 1 || r.P.Cross[0].End != "32" || !strings.Contains(r.Last, "hold short runway 32") {
		t.Error(r.Last, r.P.Cross)
	}
}

// Back to the parking from near the old holding point: the crossing announced was forgotten.
func TestCrossingBack(t *testing.T) {
	r, _ := crossRig(t)
	hold := r.P.Hold.Pos
	r.S.Own.Pos, r.S.Own.Q = hold, nil
	r.Run(2)
	r.P.Phase, r.P.Landed = model.PhRollout, true
	r.hear("colt 1 1, runway vacated")
	if !strings.Contains(r.Last, "hold short runway") {
		t.Fatal(r.Last)
	}
	r.Run(5)
	if len(r.P.Cross) == 0 {
		t.Error("the crossing is forgotten")
	}
}

// On every route of the charts, from the parking and from places all around, each runway on the way
// is cleared before the aircraft enters it, and is behind once it has left it.
func TestCrossingEverywhere(t *testing.T) {
	routes, crossings := 0, 0
	for _, f := range geo.Fields {
		if len(f.Strips) < 2 {
			continue
		}
		for _, s := range f.Strips {
			for _, rwy := range []string{s.RwyA, s.RwyB} {
				from := []geo.Vec{s.Parking}
				for k := range 8 {
					from = append(from, s.Center().Add(geo.DirVec(float64(k)*45).Mul(1500)))
				}
				for _, p := range from {
					if r := s.Route(p, rwy); r != nil && !r.Loose && len(s.Crossed(append([]geo.Vec{p}, r.Path...))) > 0 {
						for _, off := range []geo.Vec{{}, {X: 15}, {X: -15}, {Y: 15}, {Y: -15}} { // no pilot is exactly on the route
							routes++
							crossings += rolled(t, s, rwy, p, off)
						}
					}
				}
			}
		}
	}
	t.Log(routes, "routes,", crossings, "crossings")
	if routes < 100 {
		t.Error("too few routes")
	}
}

// rolled taxies to a runway, ten metres per second, and returns the number of runways crossed.
func rolled(t *testing.T, s *geo.Airfield, rwy string, from, off geo.Vec) (n int) {
	r := newFlight(s, s)
	r.S.Own.Pos, r.P.Rwy, r.P.Phase, r.P.Contacted = from, rwy, model.PhTaxi, true
	r.Run(1)
	if r.E.Ground.TaxiRoute(r.P); r.P.Hold == nil { // it starts on the runway
		return 0
	}
	name := fmt.Sprintf("%s %s %s from %.0f %.0f, %v aside", s.Map, s.Name, rwy, from.X, from.Y, off)
	for _, to := range r.P.Hold.Path {
		to = to.Add(off)
		for v := to.Sub(r.S.Own.Pos); v.Len() > 1; v = to.Sub(r.S.Own.Pos) {
			r.S.Own.Pos, r.S.Own.Q = r.S.Own.Pos.Add(v.Mul(min(1, 10/v.Len()))), nil
			left := len(r.P.Cross)
			r.Run(1)
			if len(r.P.Cross) < left {
				n++
			}
			if r.P.CrossOn && !r.P.Crossed {
				t.Errorf("%s: on %s without a clearance\n%s", name, r.P.Cross[0].End, strings.Join(r.log, "\n"))
				return n
			}
		}
	}
	if off == (geo.Vec{}) && strings.Contains(strings.Join(r.Out, "\n"), "without clearance") {
		t.Errorf("%s: cleared, then blamed\n%s", name, strings.Join(r.log, "\n"))
	}
	if len(r.P.Cross) > 0 {
		t.Errorf("%s: %s is still to be crossed\n%s", name, r.P.Cross[0].End, strings.Join(r.log, "\n"))
	}
	return n
}
