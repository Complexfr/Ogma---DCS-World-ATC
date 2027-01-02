package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// Feedback from the flight of 27/12: repeated instruction taken for a report.
func TestReportEcho(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.P.Svc, r.P.Phase = station.Military, model.PhEnroute
	r.Hear("Georgia Military, Colt 1-1, request tactical clearance")
	for i := 0; !strings.Contains(r.Last, "report operations complete") && i < 3; i++ {
		r.P.XP.Wait, r.P.CodeBy = false, r.E.Transponder.Org(r.P)
		r.P.Code = "3731"
		r.Hear("Colt 1-1, request tactical clearance")
	}
	r.Want("report operations complete")
	for _, s := range []string{"One zero one three will report to operation complete, code one one.", "QNH 1015, report operation complete, Colt 1-1", "own separation, QNH 1015, operations complete, Colt 1-1"} {
		r.Now = r.Now.Add(8 * time.Second)
		r.Hear(s)
		if r.Last != "" || r.P.Rule != station.Tactical {
			t.Errorf("%q : %q", s, r.Last)
		}
	}
	r.Hear("Colt 1-1, operations complete")
	r.Want("roger, operations complete")
}

func TestAskFrequency(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	for s, want := range map[string]string{
		"Colt one one gives me frequency of um air military uh regulation uh organized.": "Georgia Military frequency",
		"Call twenty one, say George A military frequency.":                              "Georgia Military frequency",
		"Call twenty one, give me Georgia military frequency.":                           "Georgia Military frequency",
		"Colt 1-1, say Kutaisi Tower frequency":                                          "Kutaisi Tower frequency 134.0",
		"Colt 1-1, what is the ground frequency":                                         "Batumi Ground frequency 131.2",
		"Colt 1-1, request frequency change":                                             "frequency change approved",
	} {
		r.Hear(s)
		r.Want(want)
	}
}

func TestTransition(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.E.QNH = 1013.25
	if r.E.Ta() != 7000 || r.E.Tl() != 90 {
		t.Error("Batumi", r.E.Ta(), r.E.Tl())
	}
	for v, want := range map[int]string{5000: "5000 feet", 7000: "7000 feet", 8000: "flight level 090", 15000: "flight level 150"} {
		if g := r.E.Lvl(v); g != want {
			t.Error(v, g)
		}
	}
	_, atis := r.E.CurrentAtis()
	if !strings.Contains(atis, "Transition level 090") {
		t.Error(atis)
	}
	r.Hear("Colt 1-1, say transition level")
	r.Want("transition altitude 7000 feet, transition level 090, ")
	// Low pressure: the level goes up, and still protects from terrain.
	r.E.QNH = 960
	if r.E.Tl() != 95 || r.E.SafeLvl(10000) != "flight level 115" {
		t.Error(r.E.Tl(), r.E.SafeLvl(10000))
	}
	r.E.QNH = 1013.25
	r.E.Tr.Own.Type = "F-16C_50"
	o := r.E.Tr.Own
	pass := func(alt, vs float64) string { o.AltFt, o.VS = alt, vs; en, _ := r.E.Transition(r.P); return en }
	pass(3000, 2000)
	if s := pass(7100, 2000); !strings.Contains(s, "set 29.92") {
		t.Error("climb", s)
	}
	if s := pass(9500, 2000); s != "" {
		t.Error("repeated", s)
	}
	if s := pass(8700, -2000); !strings.Contains(s, "set altimeter 29.92") {
		t.Error("descent", s)
	}
	o.AltFt = 15000
	r.P.IFR.On = true
	r.E.Instruments.Level(r.P, nlu.Parsed{Norm: "request descent 5000 feet"}, o)
	r.Want("descend 5000 feet, altimeter 29.92, QNH 1013, transition level 090")
	r.E.Instruments.Level(r.P, nlu.Parsed{Norm: "request descent 8000 feet"}, o)
	r.Want("8000 feet not available, transition layer, descend 7000 feet")

	for _, f := range geo.Fields {
		e := atc.New(f)
		e.QNH = 1013.25
		ta, tl := e.Ta(), e.Tl()
		if geo.ZoneOf[f].Old {
			if ta != 0 || e.Lvl(20000) != "20000 feet" {
				t.Error(f.Name, "1944", ta)
			}
			continue
		}
		if geo.ZoneOf[f].TransitionAltitude == 0 && float64(ta) < f.ElevFt+3000 || ta > 18000 || tl*100 < ta || tl%5 != 0 {
			t.Error(f.Map, f.Name, ta, tl)
		}
	}
	e := atc.New(geo.FieldNamed("Nevada", "Nellis"))
	for q, want := range map[float64]int{1013.3: 180, 1000: 190, 975: 200} {
		if e.QNH = q; e.Ta() != 18000 || e.Tl() != want {
			t.Error("Nevada", q, e.Ta(), e.Tl())
		}
	}
}

// Simple information requests, as said and as heard, with each controller
// (feedback from the flight of 27/12).
func TestInfoAsks(t *testing.T) {
	asks := map[string][]string{
		"QNH 1013":         {"say QNH", "request QNH", "what's the QNH", "confirm QNH", "say again QNH", "say again the altimeter", "request altimeter", "give me the QNH please", "QNH", "say Queen H", "request Q and H", "request queen age", "requests cue n h", "can I have the QNH", "altimeter setting"},
		"runway 31":        {"say runway in use", "request runway in use", "what is the runway in use", "say again runway in use", "which runway is active", "what's the active runway", "say again, runway news.", "say again or anyway in news.", "Request Renewing News.", "request runway", "runway in use", "confirm runway in use", "request landing information", "request airfield information", "request weather", "say weather", "what's the visibility"},
		"wind 290":         {"say wind", "request wind", "wind check", "what's the wind", "say again wind", "request wind information"},
		"transition level": {"say transition level", "request transition level", "what's the transition level", "say again transition level"},
		"frequency":        {"say approach frequency", "what is the tower frequency", "say military frequency", "give me ground frequency"},
	}
	for _, svc := range []string{station.Ground, station.Tower, station.Approach, station.Civil, station.Military, station.Awacs, station.Jtac, station.Range} {
		place := "inbound"
		if svc == station.Ground || svc == station.Tower {
			place = "parking"
		}
		for want, l := range asks {
			for i, x := range l {
				r := simkit.NewRig(t, place)
				r.E.QNH, r.E.WindOK, r.E.WindDir, r.E.WindKt = 1013, true, 290, 6
				r.Now = r.Now.Add(time.Second)
				r.Last = ""
				says := []string{"Colt 1-1, " + x}
				if i%2 == 0 { // first contact, then mid-exchange
					says = append(says, "Call twenty one, "+x)
				}
				for _, s := range says {
					r.Last = ""
					if station.IsSide(svc) {
						r.E.HearSide(svc, s)
					} else {
						if r.P.Svc != svc {
							r.P.Svc, r.P.New = svc, true
						}
						r.E.Hear(r.P, s)
					}
					if !strings.Contains(r.Last, want) && !strings.Contains(r.Last, "Approach on 131.4") {
						q := nlu.Parse(s, "Colt 1-1", nil, geo.Batumi)
						t.Errorf("%s %q : %q [%s %.2f %s]", svc, s, r.Last, q.Intent, q.Score, q.Norm)
					}
					r.Now = r.Now.Add(50 * time.Second)
				}
			}
		}
	}
	// "Cultureman, confirm" does answer "confirm overhead break".
	r := simkit.NewRig(t, "inbound")
	r.P.Confirm = &nlu.Parsed{Intent: "overhead", Score: 1}
	r.P.Last, r.P.LastAt = "confirm overhead break", r.Now
	r.Hear("Cultureman, confirm.")
	r.Want("overhead approach approved")
}
