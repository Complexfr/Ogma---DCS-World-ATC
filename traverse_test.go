package main

import (
	"strings"
	"testing"
)

// Cologne, runway 14L from parking: 07/25 is in between.
func crossRig(t *testing.T) (*flight, *Airfield) {
	f := fieldNamed("Allemagne", "Cologne")
	r := newFlight(f, f.stripOf("14L"))
	r.t = t
	r.run(3)
	r.hear("cologne ground, colt 1 1, request taxi runway 14 left")
	if !strings.Contains(r.last, "hold short runway") {
		t.Fatal(r.last)
	}
	return r, f
}

func TestCrossing(t *testing.T) {
	// Clear: crossing cleared on its own, only once.
	r, _ := crossRig(t)
	r.hear("taxi holding point alpha runway 14 left, hold short runway 07, colt 1 1")
	if r.last != "" {
		t.Error("readback:", r.last)
	}
	if !r.wait(1200, func() bool { return strings.Contains(r.last, "cross runway") }) {
		t.Fatal("never cleared", r.log)
	}
	rw := r.e.crossName(r.p, r.p.cross[0])
	if !strings.Contains(r.out[0], "hold short runway "+rw) || !strings.Contains(r.last, "cross runway "+rw) {
		t.Error("runway name changed along the way:", r.out[0], r.last)
	}
	r.hear("cross runway " + strings.TrimPrefix(rw, "0") + ", colt 1 1")
	if strings.Contains(r.last, "negative") {
		t.Error(r.last)
	}
	r.run(240)
	r.hear("cologne tower, colt 1 1, ready for departure")
	if !strings.Contains(r.last, "line up and wait") && !strings.Contains(r.last, "cleared for takeoff") {
		t.Error(r.last)
	}

	// "ready" before having crossed: the crossing first.
	r, _ = crossRig(t)
	r.hear("cologne tower, colt 1 1, ready for departure")
	if !strings.Contains(r.last, "cross runway") || strings.Contains(r.last, "line up") {
		t.Error(r.last)
	}

	// An aircraft on short final to the other runway: wait, then cross.
	r, _ = crossRig(t)
	x := r.p.cross[0]
	d := 2.9 * nm
	land := func() { // it moves at 70 m/s, then starts over
		if d -= 70.0 / 4; d < 0.5*nm {
			d = 2.9 * nm
			delete(r.e.Tr.Others, "x")
		}
		la, lo := x.Geo(x.From(x.RwyA, d, 0))
		r.e.Tr.Put(Obs{ID: "x", Type: "C-130", Lat: la, Lon: lo, AltM: x.ElevFt*ft + d*0.05, AGLm: d * 0.05, Side: "Allies"}, r.now)
	}
	if !r.wait(1200, func() bool { land(); return strings.Contains(r.last, "traffic") }) {
		t.Fatal("traffic ignored: ", strings.Join(r.log, "\n"))
	}
	if strings.Contains(strings.Join(r.out, "\n"), "cross runway") {
		t.Error("crossing in front of an aircraft on final")
	}
}
