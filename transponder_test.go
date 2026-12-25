package main

import (
	"strings"
	"testing"
)

func TestPlaneModes(t *testing.T) {
	for typ, want := range map[string]string{"FA-18C_hornet": "1234", "F-15C": "1234", "F-5E-3": "134", "AJS37": "34", "MiG-29A": "", "MiG-29G": "3",
		"F-86F Sabre": "123", "P-51D-30-NA": "", "SpitfireLFMkIX": "", "Ka-50_3": "", "Su-25T": "", "Inconnu": "3", "M-2000C": "1234", "A-10C_2": "1234", "A-10A": "1234"} {
		if g, _ := modesOf(typ); g != want {
			t.Errorf("%s : %q", typ, g)
		}
	}
	for typ := range planeRadios { // chaque avion connu a sa ligne
		u, ok := strings.ToUpper(typ), false
		for _, x := range planeModes {
			ok = ok || strings.HasPrefix(u, x.key)
		}
		if !ok {
			t.Error("transpondeur inconnu :", typ)
		}
	}
}

// Un nouveau code à chaque organisme, le même entre approche, tour et sol.
func TestNewCodePerUnit(t *testing.T) {
	r := newRig(t, "far")
	seen := map[string]bool{}
	step := func(svc, s string) string {
		r.run(10)
		if routeSvc(svc) {
			r.route(svc, s)
		} else {
			r.tuned(svc, s)
		}
		return r.p.Code
	}
	for _, x := range [][2]string{{svcApproach, "Batumi Approach, Colt 1-1, inbound for landing"}, {svcMilitary, "Georgia Military, Colt 1-1, tactical"}, {svcCivil, "Tbilisi Radar, Colt 1-1, VFR"}, {svcApproach, "Batumi Approach, Colt 1-1, inbound for landing"}} {
		c := step(x[0], x[1])
		if len(c) != 4 || seen[c] || !strings.Contains(r.last, "squawk "+c) {
			t.Errorf("%s : code %s, %q", x[0], c, r.last)
		}
		if strings.Contains(r.last, "mode 4") != (x[0] == svcMilitary) {
			t.Error("modes militaires :", r.last)
		}
		seen[c] = true
	}
	c := r.p.Code
	if step(svcTower, "Batumi Tower, Colt 1-1, 5 miles, inbound"); r.p.Code != c || strings.Contains(r.last, "squawk") {
		t.Error("la tour a changé le code :", r.last)
	}
}

func TestNoTransponder(t *testing.T) {
	r := newRig(t, "far")
	r.s.Own.typ = "MiG-15bis"
	r.run(3)
	r.route(svcMilitary, "Georgia Military, Colt 1-1, tactical")
	r.want("identified by position, military tactical")
	if strings.Contains(r.last, "squawk") || strings.Contains(r.last, "mode") {
		t.Error(r.last)
	}

	r = newRig(t, "far")
	r.s.Own.typ = "F-5E-3"
	r.run(3)
	r.route(svcMilitary, "Georgia Military, Colt 1-1, tactical")
	r.want("mode 1 code")
	r.e.SetXP(atoi(r.p.Code), false)
	r.e.SetModes(-1, true)
	n := r.said("mode 1 not observed")
	for i := 0; i < 60 && !n(); i++ {
		r.e.SetXP(atoi(r.p.Code), false)
		r.run(1)
	}
	if !n() {
		t.Error("mode 1 éteint non signalé")
	}
	r.route(svcMilitary, "Colt 1-1, negative mode 4")
	r.want("roger, negative mode 4")
	r.run(5)
	r.route(svcMilitary, "Colt 1-1, transponder inoperative")
	r.want("negative transponder, identified by position")
	r.run(10)
	r.route(svcCivil, "Tbilisi Radar, Colt 1-1, VFR")
	if strings.Contains(r.last, "squawk") {
		t.Error(r.last)
	}
}

func atoi(s string) (n int) {
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return
}
