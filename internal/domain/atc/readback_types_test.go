package atc_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// told is an instruction the pilot has just received, and ways to read it back, as speech
// recognition writes them.
type told struct {
	place, svc string
	phase      string
	kind, rwy  string
	code       string
	last       string
	back       []string
}

// The instructions of every position, each read back in several ways: nothing may be answered, and
// nothing may change. The first ones come from a real flight (01/01/2027).
var instructions = []told{
	{"far", station.Info, model.PhLeft, "", "", "0077", "flight information service terminated, squawk 0077, frequency change approved, good day", []string{
		"Zero zero seven seven, and I'm on goodbye.", "squawk zero zero seven seven, goodbye, Colt 1-1", "zero zero seven seven, leaving frequency, Colt 1-1",
		"Squawking 0077, frequency change approved, good day, Colt 1-1", "Roger, good day, Colt 1-1", "Goodbye", "Bye bye Colt one one"}},
	{"far", station.Info, model.PhEnroute, "", "", "0077", "flight information service, QNH 1023, altimeter 30.21, report leaving the frequency", []string{
		"We'll report uh learning frequency uh Colt one one uh one zero two three three zero two one", "QNH 1023, will report leaving the frequency, Colt 1-1",
		"one zero two three, wilco, Colt 1-1", "one zero two three, report leaving frequency, Colt one one"}},
	{"far", station.Civil, model.PhEnroute, "regime", "", "6161", "civil V F R, maintain V M C, own navigation, maximum flight level 200", []string{
		"VFR maintaining V and C on navigation, maximum flight level uh two zero zero normal one one.", "VFR, maintain VMC, own navigation, maximum flight level 200, Colt 1-1",
		"maintaining VMC, max level two zero zero, Colt 1-1", "maximum two hundred, own navigation, Colt 1-1", "own navigation, flight level two zero zero maximum, Colt 1-1"}},
	{"far", station.Civil, model.PhEnroute, "", "", "6161", "squawk 6161, identified, say V F R or I F R and destination", nil},
	{"far", station.Civil, model.PhEnroute, "regime", "", "6161", "squawk 6161, civil I F R, cleared direct Kutaisi, heading 045, 32 miles, climb flight level 090", []string{
		"cleared direct Kutaisi, heading zero four five, climbing flight level zero nine zero, Colt 1-1", "direct Kutaisi, climb level nine zero, squawk six one six one, Colt 1-1",
		"six one six one, direct Kutaisi, zero four five, climbing zero nine zero", "heading 045, climb FL090, Colt 1-1"}},
	{"far", station.Civil, model.PhLeft, "", "", "0061", "radar service terminated, squawk 0061, frequency change approved, good day", []string{
		"zero zero six one, goodbye, Colt 1-1", "squawk 0061, leaving frequency, bye", "radar service terminated, zero zero six one, Colt 1-1", "Thank you, goodbye"}},
	{"far", station.Civil, model.PhEnroute, "contact", "", "6161", "leaving Tbilisi Radar airspace in 8 miles, contact Rostov Control on 128.5, good day", []string{
		"one two eight decimal five, goodbye, Colt 1-1", "contact Rostov Control 128.5, Colt 1-1", "switching one two eight five, bye bye", "leaving the airspace, Rostov one two eight decimal five, Colt 1-1"}},
	{"far", station.Military, model.PhEnroute, "regime", "", "3731", "squawk 3731, military tactical, operate at own discretion, own separation, QNH 1013, altimeter 29.92, report operations complete", []string{
		"squawk three seven three one, own separation, will report operations complete, Colt 1-1", "three seven three one, one zero one three, wilco, Colt 1-1", "own discretion, own separation, report ops complete, Colt 1-1"}},
	{"far", station.Approach, model.PhInbound, "vector", "31", "4512", "turn left heading 270, descend 3000 feet, vectors I L S runway 31", []string{
		"left heading two seven zero, descending three thousand feet, Colt 1-1", "left two seven zero, down to 3000, Colt 1-1", "heading 270, 3 thousand, ILS three one, Colt one one", "two seven zero three thousand"}},
	{"far", station.Approach, model.PhInbound, "", "", "4512", "squawk 4512 ident", nil},
	{"far", station.Approach, model.PhInbound, "join", "31", "4512", "squawk 4512, proceed to November, 2500 feet or below, runway 31, QNH 1013, altimeter 29.92, report November", []string{
		"four five one two, proceeding to November, two thousand five hundred or below, runway three one, one zero one three, Colt 1-1", "to November, 2500 feet, will report November, Colt 1-1", "QNH 1013, next report November, Colt 1-1"}},
	{"far", station.Approach, model.PhInbound, "contact", "", "4512", "contact Batumi Tower on 131.0", []string{
		"one three one decimal zero, goodbye, Colt 1-1", "tower one three one zero, Colt 1-1", "switching to Batumi Tower on 131, Colt 1-1", "one three one decimal zero, good day"}},
	{"parking", station.Ground, model.PhTaxi, "taxi", "31", "5403", "taxi to holding point Alpha, runway 31, via Charlie, Bravo and November, QNH 1023, altimeter 30.21, squawk 5403, contact Batumi Tower on 131.0 when ready", []string{
		"The man one one taxiing via Charlie, Brevoo and November, will hold uh alpha, switching uh one, three, one, decimal zero when ready.",
		"taxi holding point Alpha, runway three one, via Charlie Bravo November, squawk five four zero three, Colt 1-1", "Alpha, runway 31, five four zero three, one zero two three, Colt 1-1",
		"Charlie, Bravo, November, holding point alpha three one, Colt 1-1", "one three one decimal zero when ready, Colt 1-1", "squawk 5403, QNH 1023, tower 131.0 when ready, Colt 1-1", "five four zero three, goodbye"}},
	{"parking", station.Ground, model.PhStart, "startup", "", "5403", "start-up approved, runway 31, QNH 1023, altimeter 30.21, temperature 8, report ready to taxi", []string{
		"start-up approved, runway 31, QNH 1023, Colt 1-1", "starting up, one zero two three, will report ready to taxi, Colt 1-1", "startup approved, wilco"}},
	{"far", station.Tower, model.PhLeft, "", "", "0075", "frequency change approved, squawk 0075, resume own navigation, good day", []string{
		"zero zero seven five uh goodbye.", "own navigation, zero zero seven five, Colt 1-1", "frequency change approved, squawking 0075, bye"}},
	{"far", station.Tower, model.PhDep, "", "", "5403", "roger, resume own navigation, report leaving the frequency", []string{
		"own navigation, will report leaving the frequency, Colt 1-1", "resume own navigation, wilco, Colt 1-1", "will call you leaving frequency, Colt 1-1"}},
	{"inbound", station.Tower, model.PhInbound, "join", "31", "", "join right downwind runway 31, QNH 1013, altimeter 29.92, report downwind", []string{
		"joining right downwind runway three one, one zero one three, will report downwind, Colt 1-1", "right downwind three one, wilco, Colt 1-1", "QNH 1013, next downwind, Colt 1-1"}},
	{"inbound", station.Tower, model.PhInbound, "join", "31", "", "enter the control zone 2000 feet or below, cross overhead, join right downwind runway 31, wind 060 degrees 5 knots, QNH 1023, altimeter 30.21, report downwind", []string{
		"One, zero, two, three, direct integration, downwind runway, three one two thousand feet, nomad run one.", "two thousand feet, cross overhead, join downwind three one, Colt 1-1", "Colt 1-1 and Wilco."}},
	{"inbound", station.Tower, model.PhPattern, "", "31", "", "number 2, follow F-16 on final, report final runway 31", []string{
		"number two, will report final, Colt 1-1", "number two behind the F-16, Colt 1-1", "number 2, wilco, Colt 1-1"}},
	{"inbound", station.Tower, model.PhCleared, "land", "31", "", "runway 31, wind 290 degrees 6 knots, cleared to land", []string{
		"cleared to land runway three one, Colt 1-1", "cleared to land 31", "clear to land, three one, Colt one one"}},
}

func TestReadbackTypes(t *testing.T) {
	for _, in := range instructions {
		for _, s := range in.back {
			r := simkit.NewRig(t, in.place)
			p := r.P
			p.Svc, p.Phase, p.Code, p.Rwy, p.Greeted, p.Contacted, p.New = in.svc, in.phase, in.code, in.rwy, true, true, false
			p.CodeV, p.CodeBy, p.Served = in.code != "" && in.code[0] == '0', r.E.Transponder.Org(p), p.Zone
			p.Last, p.LastKind, p.LastRwy, p.LastAt = in.last, in.kind, in.rwy, r.Now
			if in.svc == station.Civil || in.svc == station.Info {
				p.Reg, p.Rule = station.CAG, station.Visual
			}
			state := func() string { return fmt.Sprint(p.Phase, p.Svc, p.Sent, p.Rwy, p.Reg, p.Rule, p.IFR.On, p.Code) }
			was := state()
			r.Now = r.Now.Add(9 * time.Second)
			r.Last = ""
			q := r.E.Hear(p, s)
			if r.Last != "" || state() != was {
				t.Errorf("ATC   %s\n PILOT %s\n ATC   %s [%s %.2f %q] %s -> %s", in.last, s, r.Last, q.Intent, q.Score, q.Norm, was, state())
			}
		}
	}
}

// A readback that comes after something else, and the code said again on request: the taxi of the
// flight of 01/01/2027, as speech recognition wrote it.
func TestLateReadback(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	p := r.P
	p.Svc, p.Greeted, p.Contacted = station.Ground, true, true
	r.Hear("Batumi Ground, Colt 1-1, request taxi")
	r.Want("taxi to holding point")
	code := p.Code
	for _, s := range []string{"Colt one one, say you gains cook.", "Colt one, one say again, squook.", "See against Croke", "say again squawk", "Colt one one series quark.", "Colt one one, say against transponder.", "confirm my squawk, Colt 1-1", "what is my squawk"} {
		r.Now = r.Now.Add(6 * time.Second)
		r.Hear(s)
		r.Want("squawk " + code)
	}
	r.Now = r.Now.Add(45 * time.Second)
	r.Hear("The man one one taxiing to November, runway " + p.Rwy + ", switching uh one, three, one, decimal zero when ready.")
	if r.Last != "" {
		t.Error(r.Last)
	}
}

// A readback with a mistake is corrected, and the service is not ended twice.
func TestWrongCodeBack(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Route(station.Info, "Tbilisi Information, Colt 1-1, good day")
	code := r.P.Code
	r.Run(20)
	r.Route(station.Info, "Colt 1-1, leaving frequency")
	r.Want("flight information service terminated, frequency change approved")
	if r.P.Code != code {
		t.Error("new code", code, r.P.Code)
	}
	r.P.Last, r.P.Code = "radar service terminated, squawk 0077, frequency change approved, good day", "0077"
	r.Now = r.Now.Add(5 * time.Second)
	r.Hear("zero zero six seven, goodbye, Colt 1-1")
	r.Want("negative, squawk 0077")
	r.Now = r.Now.Add(5 * time.Second)
	r.Hear("zero zero seven seven, goodbye, Colt 1-1")
	if r.Last != "" {
		t.Error(r.Last)
	}
}

// The arrival of the flight of 01/01/2027: what is requested is not taken for a report.
func TestArrivalRequests(t *testing.T) {
	for s, want := range map[string]string{
		"Request five nautical miles initial point, Colt one one.":          "overhead approach approved runway 13, 1600 feet, report 5 mile initial",
		"Colt one one requests a direct integration downwind for one three": "downwind runway 13, 1600 feet, report downwind",
		"Colt one one, you confirm direct integration downwind.":            "downwind runway 13, 1600 feet, report downwind",
		"Colt 1-1, request direct downwind":                                 "downwind runway 13, 1600 feet, report downwind",
		"Colt one one request pattern altitude.":                            "circuit altitude 1600 feet",
		"Colt one one requests altitude pattern.":                           "circuit altitude 1600 feet",
		"Colt one one request override altitude brake.":                     "circuit altitude 1600 feet",
		"Colt one one initial":                                              "report 5 mile initial",
	} {
		r := simkit.NewRig(t, "inbound")
		r.P.Svc, r.P.Greeted, r.P.Contacted = station.Tower, true, true
		r.Hear(s)
		r.Want(want)
		if strings.Contains(r.Last, "report base") {
			t.Error(s, r.Last)
		}
	}
	r := simkit.NewRig(t, "inbound")
	r.P.Svc = station.Tower
	r.P.Confirm, r.P.Last = &nlu.Parsed{Intent: "overhead", Score: 1}, "confirm overhead break"
	r.Hear("Colt one one confirm overhead brake, say altitude.")
	r.Want("circuit altitude 1600 feet, ")
}

// After the landing, the exit comes by itself, even when a touch-and-go was expected, and also on
// "speed under control" (flight of 01/01/2027).
func TestLandingRoll(t *testing.T) {
	land := func(kind string) *simkit.Rig {
		r := simkit.NewRig(t, "inbound")
		r.P.Svc, r.P.Greeted, r.P.Contacted = station.Tower, true, true
		r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
		r.P.Phase, r.P.Kind, r.P.Rwy, r.P.LastRwy = model.PhCleared, kind, "13", "13"
		r.P.Last, r.P.LastKind, r.P.LastAt = "runway 13, wind 290 degrees 6 knots, cleared touch and go, check gear down", "land", r.Now
		r.Now = r.Now.Add(8 * time.Second)
		return r
	}
	onRunway := func(r *simkit.Rig, kt float64) {
		o := r.E.Tr.Own
		o.Ground, o.Pos, o.GS, o.AltFt = true, r.E.F.Center(), kt, r.E.F.ElevFt
	}
	r := land("tg")
	r.Hear("Colt one, one landing, runway one three, full stop.")
	r.Want("cleared to land")
	for _, s := range []string{"Colt one one, uh speed under control.", "Colt one one speed is controlled", "Colt one one request vacate the runway."} {
		for _, svc := range []string{station.Tower, station.Ground} {
			r = land("tg")
			r.P.Svc = svc
			onRunway(r, 45)
			r.Hear(s)
			r.Want("vacate ")
			if svc == station.Tower {
				r.Want("when vacated contact Batumi Ground on ")
			}
		}
	}
	r = land("tg")
	onRunway(r, 20)
	r.E.Tick()
	r.Want("vacate ")
}

// "Good day" on a new frequency is a greeting, after a first call that was not understood.
func TestGoodDayAfterMiss(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.P.Svc, r.P.New, r.P.Greeted = station.Ground, true, true
	r.P.Last, r.P.LastKind, r.P.LastAt = "contact Batumi Ground on 131.2", "contact", r.Now
	r.Now = r.Now.Add(8 * time.Second)
	r.Hear("One, three, one odd, similar two, number one, one")
	if r.Last != "" {
		t.Error(r.Last)
	}
	r.P.Misses = 2
	r.Hear("Sukumigra, Colt one one. Good day.")
	r.Want("pass your message")
}
