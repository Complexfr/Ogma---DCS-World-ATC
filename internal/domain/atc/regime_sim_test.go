package atc_test

import (
	"fmt"
	"strings"
	"testing"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

func TestCivilToMilitary(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Tuned("approach", "Batumi Approach, Colt 1-1, request civil control")
	r.Want("contact Tbilisi Radar on 125.75")
	r.Run(8)
	r.Route(station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	r.Want("civil V F R, maintain V M C")
	civ := r.P.Code
	if len(civ) != 4 || r.P.CodeV {
		t.Error("individual code expected:", civ)
	}
	r.Run(10)
	r.Route(station.Civil, "Colt 1-1, request military control, tactical")
	r.Want("civil V F R terminated, contact Georgia Military")
	r.Run(8)
	r.Route(station.Military, "Georgia Military, Colt 1-1, with you")
	r.Want("military tactical, operate at own discretion")
	r.Want("squawk " + r.P.Code + ", mode 1 code ")
	r.Want("mode 4 on")
	if r.P.CodeV || len(r.P.Code) != 4 || r.P.Code == civ {
		t.Error("individual code expected:", r.P.Code)
	}
	r.Run(10)
	r.Route(station.Military, "Colt 1-1, operations complete, request IFR to Kutaisi")
	r.Want("tactical phase terminated, cleared direct Kutaisi")
	r.Run(10)
	r.Route(station.Military, "Colt 1-1, request civil control IFR")
	r.Want("military I F R terminated, contact Tbilisi Radar")
	r.Run(8)
	r.Route(station.Civil, "Tbilisi Radar, Colt 1-1")
	r.Want("civil I F R")
	r.Want("cleared direct Kutaisi")
	r.Run(10)
	r.Route(station.Civil, "Colt 1-1, request landing at Batumi")
	r.Want("contact Batumi Approach")
	r.Run(8)
	r.Tuned("approach", "Batumi Approach, Colt 1-1, with you")
	if strings.Contains(r.Last, "Radar on") || r.Last == "" {
		t.Errorf("sent back: %q", r.Last)
	}
}

func TestGroundMilitary(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.Tuned("ground", "Batumi Ground, Colt 1-1, request military VFR departure")
	r.Want("military V F R approved, squawk 00")
	r.Want("contact Georgia Military")
}

func TestIdentDensity(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Route(station.Civil, "Tbilisi Radar, Colt 1-1, VFR") // alone: no ident
	r.Want("civil V F R")
	if strings.Contains(r.Last, "ident,") || strings.Contains(r.Last, " ident") {
		t.Error("ident requested without traffic:", r.Last)
	}

	r = simkit.NewRig(t, "far")
	r.Crowd(4)
	r.Route(station.Military, "Georgia Military, Colt 1-1, tactical")
	r.Want("squawk ")
	r.Want(" ident")
	r.Run(5)
	r.Route(station.Military, "squawk ident, Colt 1-1")
	r.Want("ident observed, ")
	r.Want("military tactical")
	n := r.Said("squawk ident")
	r.Run(400)
	if n() {
		t.Error("new ident in medium traffic")
	}

	r = simkit.NewRig(t, "far")
	r.Crowd(12)
	r.Route(station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	r.Want(" ident")
	r.E.Regimes.SetXP(0, true) // SRS sees the ident
	r.Until(20, "ident lu", r.Said("ident observed"))
	n = r.Said("squawk ident")
	r.Until(400, "nouvel ident en trafic dense", n)
}

func TestIdentSilent(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Crowd(4)
	r.Route(station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	r.Want(" ident")
	r.Until(60, "relance", r.Said("ident not observed"))
	r.Until(60, "identifié par la position", r.Said("identified by position"))
}

func TestWrongCode(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Route(station.Military, "Georgia Military, Colt 1-1, tactical")
	code := 1234
	if r.P.Code == "1234" { // codes are drawn at random
		code = 4321
	}
	f := r.Said(fmt.Sprint("I read ", code))
	for i := 0; i < 60 && !f(); i++ {
		r.E.Regimes.SetXP(code, false)
		r.Run(1)
	}
	if !f() {
		t.Error("wrong code not reported")
	}
}

func TestTheatres(t *testing.T) {
	for _, c := range []struct{ m, f, say, want string }{
		{"Nevada", "Mesquite", "Nellis Control, Colt 1-1, tactical", "cleared to operate in the range, military assumes responsibility for separation"},
		{"Allemagne", "Ramstein", "Germany Military, Colt 1-1, tactical", "operational air traffic tactical"},
		{"Irak", "Al Taji", "Kingpin, Colt 1-1, tactical", "military tactical"},
	} {
		r := simkit.NewRig(t, "far")
		f := geo.FieldNamed(c.m, c.f)
		r.E.SetField(f)
		r.S.Move(f)
		r.P = r.E.Pilot("own", "Colt 1-1")
		r.Run(3)
		r.Route(station.Military, c.say)
		r.Want(c.want)
	}
	r := simkit.NewRig(t, "far")
	f := geo.FieldNamed("Nevada", "Mesquite")
	r.E.SetField(f)
	r.S.Move(f)
	r.P = r.E.Pilot("own", "Colt 1-1")
	r.Run(3)
	r.Route(station.Civil, "Los Angeles Center, Colt 1-1, VFR")
	r.Run(10)
	r.Route(station.Civil, "Colt 1-1, leaving frequency")
	r.Want("squawk 1200")
	for _, f := range geo.Fields {
		if f.Map == "Normandie" {
			e := atc.New(f)
			if geo.ZoneOf[f].Civil != "" || len(e.Listeners([]float64{125.05})) != 0 {
				t.Error("en-route control in Normandy")
			}
			break
		}
	}
}
