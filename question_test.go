package main

import "testing"

func TestTargetedQuestions(t *testing.T) {
	r := newRig(t, "hold")
	p := r.p
	p.Phase, p.Rwy = phHold, "13"
	r.hear("Colt 1-1, banana helicopter spoon")
	r.want("ready for departure")
	r.hear("affirm")
	r.want("cleared for takeoff")
	r = newRig(t, "inbound")
	r.hear("inbound for landing")
	r.hear("Colt 1-1, banana helicopter spoon")
	r.want("say your position")
}

func TestRepair(t *testing.T) {
	for _, c := range []struct{ text, phase, intent string }{
		{"Colton one, don't mean the runway one three", phPattern, "downwind"},
		{"Colt one one Hanway vacated", phRollout, "vacated"},
		{"Colt one one, are born", phDep, "airborne"},
	} {
		e := newEngine(batumi)
		p := e.Pilot("own", "Colt 1-1")
		p.Phase, p.Rwy = c.phase, "13"
		if q := parse(c.text, "Colt 1-1", e.prior(p), batumi); q.Intent != c.intent || q.Score < 0.55 {
			t.Errorf("%q -> %s %.2f [%s]", c.text, q.Intent, q.Score, q.Norm)
		}
	}
}
