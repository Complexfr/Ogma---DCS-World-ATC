package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/geo"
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
	if strings.Contains(r.Last, "negative") {
		t.Error(r.Last)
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

// From the east of Balad to runway 30, the taxiways cross 14/32 at one end, then at the other:
// the second time, nothing was said and the aircraft crossed without clearance.
func TestCrossingTwice(t *testing.T) {
	f := geo.FieldNamed("Irak", "Balad")
	r := newFlight(f, f.StripOf("30"))
	r.T = t
	o := f.StripOf("14")
	from := geo.DirVec(o.Course).Mul(258).Add(geo.DirVec(o.Course + 90).Mul(1191))
	r.S.Own.Pos = r.S.F.Local(o.Geo(from))
	r.Run(3)
	r.hear("balad ground, colt 1 1, request taxi runway 30")
	if !strings.Contains(r.Last, "hold short runway 14") {
		t.Fatal(r.Last)
	}
	for _, rw := range []string{"14", "32"} {
		if !r.wait(1200, func() bool { return strings.Contains(r.Last, "cross runway "+rw) }) {
			t.Fatalf("%s: never cleared\n%s", rw, strings.Join(r.log, "\n"))
		}
	}
}
