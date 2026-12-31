package main

import (
	"strings"
	"testing"
	"time"
)

// Flight of 24/12: approach handed off to tower, which sent the pilot back to approach.
func TestHandoffs(t *testing.T) {
	r := fly(t, batumi, "", "far")
	say := func(f float64, s string) string {
		r.last = ""
		r.now = r.now.Add(8 * time.Second)
		r.e.Receive(r.p, s, []float64{f})
		return r.last
	}
	say(131.0, "Batumi Tower, Colt 1-1, request vectors")
	r.want("contact Batumi Approach on 131.4")
	say(131.4, "Batumi Approach, Colt 1-1, good day") // the request carried over
	r.want("radar contact, vectors")
	r.until(600, "handoff to tower", r.said("contact Batumi Tower on 131.0"))
	n := len(r.out)
	r.run(50)
	for _, s := range r.out[n:] {
		if strings.Contains(s, "contact Batumi Tower") {
			t.Error("handoff repeated too early:", s)
		}
	}
	back := func(s string) {
		if strings.Contains(s, "Approach on") || s == "" {
			t.Error("sent back or silent:", s)
		}
	}
	back(say(131.0, "Batumi Tower, Colt 1-1, good day, request visual approach final runway 13"))
	back(say(131.0, "Colt 1-1 request vectors"))
	r.run(30)
	back(say(131.0, "Colt 1-1 inbound for landing"))
	for _, s := range r.out[n:] {
		t.Log(s)
	}
	// Genuine reason: after a go-around, the pilot asks for vectors again.
	say(131.0, "Colt 1-1 going around")
	r.want("go around")
	r.now = r.now.Add(40 * time.Second)
	say(131.0, "Colt 1-1 request vectors")
	r.want("contact Batumi Approach")

	// Ground to tower, then tower to ground.
	r = fly(t, batumi, "", "parking")
	say(131.2, "Batumi Ground, Colt 1-1, request taxi")
	r.want("contact Batumi Tower")
	r.until(300, "stop", func() bool { return r.stopped() && len(r.s.Own.q) == 0 })
	for _, s := range []string{"Batumi Tower, Colt 1-1, good day", "Colt 1-1 request taxi"} {
		if x := say(131.0, s); strings.Contains(x, "contact") || x == "" {
			t.Error(s, "->", x)
		}
	}
	say(131.0, "Colt 1-1 ready for departure")
	r.cleared()
}

func TestFlight24Dec(t *testing.T) {
	kob := fieldNamed("Caucase", "Kobuleti")
	for _, c := range []struct{ say, intent string }{
		{"Colt one in base.", "base"}, {"Colt one one in bays", "base"}, {"Colt one one Dunwin runway zero seven", "downwind"},
		{"Colt one one is for touching", "landing"}, {"Colt one one a bird.", "abortapp"}, {"Abort, abort, abort.", "abortapp"}, {"Colt one one, cancel last request.", "abortapp"},
		{"Colt one one console last request", "abortapp"}, {"Colt one one agree.", "affirm"}, {"We'll report in base", "ack"},
		{"Colt one one adding a zero nine zero turning left runway zero seven", "position"}, {"Alt one one turning right to zero seven zero.", "position"},
		{"Colt one one good day to ships F eighteen request over a break", "overhead"},
	} {
		if p := parse(c.say, "Colt 1-1", nil, kob); p.Intent != c.intent || p.Score < 0.72 || p.Station != nil {
			t.Errorf("%q : %+v", c.say, p)
		}
	}
	last := "radar contact, vectors for visual approach runway 07, turn right heading 265, altitude 3000 feet"
	for s, ok := range map[string]bool{"2653 thousand feet": true, "heading 265 3 thousand feet": true, "heading 180": false, "mm": false} {
		if echoes(s, last) != ok {
			t.Error(s)
		}
	}
}
