package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/geo"
)

// Flight of 24/12: approach handed off to tower, which sent the pilot back to approach.
func TestHandoffs(t *testing.T) {
	r := fly(t, geo.Batumi, "", "far")
	say := func(f float64, s string) string {
		r.Last = ""
		r.Now = r.Now.Add(8 * time.Second)
		r.E.Receive(r.P, s, []float64{f})
		return r.Last
	}
	say(131.0, "Batumi Tower, Colt 1-1, request vectors")
	r.Want("contact Batumi Approach on 131.4")
	say(131.4, "Batumi Approach, Colt 1-1, good day") // the request carried over
	r.Want("radar contact, vectors")
	r.Until(600, "handoff to tower", r.Said("contact Batumi Tower on 131.0"))
	n := len(r.Out)
	r.Run(50)
	for _, s := range r.Out[n:] {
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
	r.Run(30)
	back(say(131.0, "Colt 1-1 inbound for landing"))
	for _, s := range r.Out[n:] {
		t.Log(s)
	}
	// Genuine reason: after a go-around, the pilot asks for vectors again.
	say(131.0, "Colt 1-1 going around")
	r.Want("go around")
	r.Now = r.Now.Add(40 * time.Second)
	say(131.0, "Colt 1-1 request vectors")
	r.Want("contact Batumi Approach")

	// Ground to tower, then tower to ground.
	r = fly(t, geo.Batumi, "", "parking")
	say(131.2, "Batumi Ground, Colt 1-1, request taxi")
	r.Want("contact Batumi Tower")
	r.Until(300, "stop", func() bool { return r.Stopped() && len(r.S.Own.Q) == 0 })
	for _, s := range []string{"Batumi Tower, Colt 1-1, good day", "Colt 1-1 request taxi"} {
		if x := say(131.0, s); strings.Contains(x, "contact") || x == "" {
			t.Error(s, "->", x)
		}
	}
	say(131.0, "Colt 1-1 ready for departure")
	r.Cleared()
}
