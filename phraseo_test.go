package main

import (
	"strings"
	"testing"
)

func TestUSStyle(t *testing.T) {
	for in, want := range map[string]string{
		"runway 21L, wind 210 degrees 12 knots, cleared to land":                    "runway 21L, wind 210 at 12, cleared to land",
		"identified, climb flight level 150, resume own navigation":                 "radar contact, climb and maintain 15000 feet, resume own navigation",
		"climb flight level 240":                                                    "climb and maintain flight level 240",
		"taxi to holding point Alpha, runway 21L, via Bravo":                        "runway 21L, taxi to Alpha, via Bravo",
		"vacate left via Bravo, when vacated contact Nellis Ground on 327.2":        "turn left at Bravo, contact Nellis Ground on 327.2",
		"backtrack approved, vacate via Bravo, report runway vacated":               "back-taxi approved, exit at Bravo, report clear of the runway",
		"go around, climb 3000 feet, left-hand circuit runway 21L, report downwind": "go around, climb and maintain 3000 feet, make left traffic runway 21L, report downwind",
		"hold short runway 21L, traffic F-16 on 2 mile final":                       "hold short of runway 21L, traffic F-16 on 2 mile final",
		"ident observed, identified":                                                "ident observed, radar contact",
	} {
		g := usStyle(in)
		if g != want {
			t.Errorf("%q\n  -> %q\n  au lieu de %q", in, g, want)
		}
		if usStyle(g) != g {
			t.Errorf("réécrit deux fois : %q", usStyle(g))
		}
	}
	if g := spoken("altimeter 29.92"); g != "altimeter two niner niner two" {
		t.Error(g)
	}
	usPoint.Store(true)
	g := spoken("contact Nellis Ground on 327.2")
	usPoint.Store(false)
	if !strings.Contains(g, "point two") {
		t.Error(g)
	}
}

func TestQFE(t *testing.T) {
	r := newRig(t, "far")
	r.e.QNH = 998
	r.hear("Batumi Tower, Colt 1-1, request QNH")
	r.want("QNH 998 hectopascals")
	r.hear("request QFE")
	r.want("QFE 99")
}
