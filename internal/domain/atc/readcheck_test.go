package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// told puts the pilot just after an instruction.
func toldRig(t *testing.T, place, svc, phase, kind, rwy, last string) *simkit.Rig {
	r := simkit.NewRig(t, place)
	p := r.P
	p.Svc, p.Phase, p.Rwy, p.Greeted, p.Contacted, p.New = svc, phase, rwy, true, true, false
	p.Last, p.LastKind, p.LastRwy, p.LastAt = last, kind, rwy, r.Now
	if i := strings.Index(last, "squawk "); i >= 0 {
		p.Code = last[i+7 : i+11]
	}
	return r
}

// A wrong value is said again until it is right, then the controller is silent.
func TestWrongReadback(t *testing.T) {
	for _, c := range []struct{ svc, phase, kind, rwy, last, wrong, want, right string }{
		{station.Approach, model.PhInbound, "vector", "31", "turn left heading 270, descend 3000 feet, vectors I L S runway 31", "left heading two eight zero, descending three thousand feet, Colt 1-1", "negative, turn left heading 270", "heading two seven zero, Colt 1-1"},
		{station.Approach, model.PhInbound, "vector", "31", "turn left heading 270, descend 3000 feet, vectors I L S runway 31", "right heading two seven zero, three thousand feet, Colt 1-1", "negative, turn left heading 270", "left heading two seven zero, Colt 1-1"},
		{station.Approach, model.PhInbound, "vector", "31", "turn left heading 270, descend 3000 feet, vectors I L S runway 31", "left heading two seven zero, descend four thousand feet, Colt 1-1", "negative, descend 3000 feet", "descend three thousand, Colt 1-1"},
		{station.Approach, model.PhInbound, "vector", "31", "turn left heading 270, descend 3000 feet, vectors I L S runway 31", "left heading two eight zero, descend four thousand feet, Colt 1-1", "negative, turn left heading 270, descend 3000 feet", "left two seven zero, three thousand feet, Colt 1-1"},
		{station.Civil, model.PhEnroute, "regime", "", "squawk 6161, civil I F R, cleared direct Kutaisi, heading 045, 32 miles, climb flight level 090", "direct Kutaisi, climbing flight level one zero zero, Colt 1-1", "negative, climb flight level 090", "flight level zero nine zero, Colt 1-1"},
		{station.Civil, model.PhEnroute, "regime", "", "squawk 6161, civil V F R, maintain V M C, own navigation, maximum flight level 200", "squawk six one one six, own navigation, Colt 1-1", "negative, squawk 6161", "six one six one, Colt 1-1"},
		{station.Civil, model.PhEnroute, "", "", "altimeter 29.97, QNH 1015, report operations complete", "QNH one zero one three, Colt 1-1", "negative, QNH 1015", "QNH one zero one five, Colt 1-1"},
		{station.Ground, model.PhTaxi, "taxi", "31", "taxi to holding point Alpha, runway 31, via Charlie, QNH 1023, altimeter 30.21, contact Batumi Tower on 131.0 when ready", "taxi holding point alpha runway three one, QNH one zero one three, Colt 1-1", "negative, QNH 1023", "one zero two three, Colt 1-1"},
		{station.Ground, model.PhTaxi, "taxi", "31", "taxi to holding point Alpha, runway 31, via Charlie, QNH 1023, altimeter 30.21, contact Batumi Tower on 131.0 when ready", "taxi holding point bravo runway three one, via charlie, Colt 1-1", "negative, holding point Alpha", "holding point alpha, Colt 1-1"},
		{station.Approach, model.PhInbound, "contact", "", "contact Batumi Tower on 131.0", "one three four decimal zero, Colt 1-1", "negative, contact Batumi Tower on 131.0", "one three one decimal zero, Colt 1-1"},
		{station.Tower, model.PhLineup, "lineup", "31", "runway 31, line up and wait", "cleared for takeoff runway three one, Colt 1-1", "negative, line up and wait", "line up and wait, Colt 1-1"},
		{station.Tower, model.PhPattern, "join", "31", "continue approach runway 31, F-16 on the runway", "cleared to land runway three one, Colt 1-1", "negative, continue approach runway 31", "continue approach, Colt 1-1"},
	} {
		r := toldRig(t, map[bool]string{true: "parking", false: "inbound"}[c.svc == station.Ground], c.svc, c.phase, c.kind, c.rwy, c.last)
		say := func(s, want string) {
			r.Now = r.Now.Add(6 * time.Second)
			r.Last = ""
			q := r.E.Hear(r.P, s)
			if want == "" && r.Last != "" || !strings.Contains(r.Last, want) {
				t.Errorf("ATC %s\n PILOT %s\n -> %q, want %q [%s %.2f %q]", c.last, s, r.Last, want, q.Intent, q.Score, q.Norm)
			}
		}
		for range 3 { // as long as it is wrong
			say(c.wrong, c.want+".")
		}
		say("Roger, Colt 1-1", "I say again, "+strings.TrimPrefix(c.want, "negative, ")+", read back")
		say(c.right, "")
		if r.P.Wrong != nil {
			t.Error("the correction still waits", c.right)
		}
	}
}

// Without an answer, the correction is said again twice. A request ends it.
func TestWrongReadbackSilence(t *testing.T) {
	r := toldRig(t, "far", station.Civil, model.PhEnroute, "", "", "descend 5000 feet")
	r.Hear("descend six thousand feet, Colt 1-1")
	r.Want("negative, descend 5000 feet")
	n := 0
	r.E.Out = func(_ *model.Pilot, s string) {
		if strings.Contains(s, "I say again, descend 5000 feet, read back") {
			n++
		}
	}
	for range 60 {
		r.Now = r.Now.Add(time.Second)
		r.S.Feed(r.E, r.Now)
		r.E.Tick()
	}
	if n != 2 {
		t.Error("said again", n, "times")
	}
	r = toldRig(t, "far", station.Civil, model.PhEnroute, "", "", "descend 5000 feet")
	r.Hear("descend six thousand feet, Colt 1-1")
	r.Hear("Colt 1-1, request QNH")
	r.Want("QNH 1")
	if r.P.Wrong != nil {
		t.Error("the request did not end the correction")
	}
}

// What is missing, garbled, or not a readback is not corrected.
func TestReadbackNotWrong(t *testing.T) {
	const vec = "turn left heading 270, descend 3000 feet, QNH 1013, altimeter 29.92, contact Batumi Tower on 131.0"
	for _, s := range []string{
		"left two seven zero, three thousand, Colt 1-1", "two seven zero, Colt 1-1", "passing five thousand feet, descending three thousand, Colt 1-1", "leaving 5000 feet, heading 270, Colt 1-1",
		"altimeter two nine nine two, Colt 1-1", "one three one, Colt 1-1", "One, three, one, the seven, zero, Colt one one", "wilco, Colt 1-1", "heading two seven, Colt 1-1", "one one three ships, heading 270",
	} {
		r := toldRig(t, "inbound", station.Approach, model.PhInbound, "vector", "31", vec)
		r.Now = r.Now.Add(6 * time.Second)
		r.Hear(s)
		if strings.Contains(r.Last, "negative") || r.P.Wrong != nil {
			t.Errorf("%q -> %q", s, r.Last)
		}
	}
}
