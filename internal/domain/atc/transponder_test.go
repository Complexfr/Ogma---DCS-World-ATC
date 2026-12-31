package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// A new code with each agency, the same one across approach, tower and ground.
func TestNewCodePerUnit(t *testing.T) {
	r := simkit.NewRig(t, "far")
	seen := map[string]bool{}
	step := func(svc, s string) string {
		r.Run(10)
		if station.EnRoute(svc) {
			r.Route(svc, s)
		} else {
			r.Tuned(svc, s)
		}
		return r.P.Code
	}
	for _, x := range [][2]string{{station.Approach, "Batumi Approach, Colt 1-1, inbound for landing"}, {station.Military, "Georgia Military, Colt 1-1, tactical"}, {station.Civil, "Tbilisi Radar, Colt 1-1, VFR"}, {station.Approach, "Batumi Approach, Colt 1-1, inbound for landing"}} {
		c := step(x[0], x[1])
		if len(c) != 4 || seen[c] || !strings.Contains(r.Last, "squawk "+c) {
			t.Errorf("%s: code %s, %q", x[0], c, r.Last)
		}
		if strings.Contains(r.Last, "mode 4") != (x[0] == station.Military) {
			t.Error("military modes:", r.Last)
		}
		seen[c] = true
	}
	c := r.P.Code
	if step(station.Tower, "Batumi Tower, Colt 1-1, 5 miles, inbound"); r.P.Code != c || strings.Contains(r.Last, "squawk") {
		t.Error("tower changed the code:", r.Last)
	}
}

func TestNoTransponder(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.S.Own.Typ = "MiG-15bis"
	r.Run(3)
	r.Route(station.Military, "Georgia Military, Colt 1-1, tactical")
	r.Want("identified by position, military tactical")
	if strings.Contains(r.Last, "squawk") || strings.Contains(r.Last, "mode") {
		t.Error(r.Last)
	}

	r = simkit.NewRig(t, "far")
	r.S.Own.Typ = "F-5E-3"
	r.Run(3)
	r.Route(station.Military, "Georgia Military, Colt 1-1, tactical")
	r.Want("mode 1 code")
	r.E.Regimes.SetXP(atoi(r.P.Code), false)
	r.E.Transponder.SetModes(-1, true)
	n := r.Said("mode 1 not observed")
	for i := 0; i < 60 && !n(); i++ {
		r.E.Regimes.SetXP(atoi(r.P.Code), false)
		r.Run(1)
	}
	if !n() {
		t.Error("mode 1 off not reported")
	}
	r.Route(station.Military, "Colt 1-1, negative mode 4")
	r.Want("roger, negative mode 4")
	r.Run(5)
	r.Route(station.Military, "Colt 1-1, transponder inoperative")
	r.Want("negative transponder, identified by position")
	r.Run(10)
	r.Route(station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	if strings.Contains(r.Last, "squawk") {
		t.Error(r.Last)
	}
}

func atoi(s string) (n int) {
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return
}
