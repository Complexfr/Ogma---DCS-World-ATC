package main

import (
	"strings"
	"testing"
	"time"
)

// park puts a stationary aircraft on the runway, d metres from the threshold and c
// from the centreline.
func (r *rig) park(id, typ string, d, c float64) func() {
	return func() { r.put(id, typ, "", r.e.F.From(r.p.Rwy, -d, c), r.e.F.ElevFt+6, 0, 0) }
}

// keep moves time forward while repeating these aircraft.
func (r *rig) keep(sec float64, l ...func()) {
	for ; sec > 0; sec-- {
		for _, f := range l {
			f()
		}
		r.run(1)
	}
}

// line puts the pilot's aircraft on the runway, at the threshold.
func (r *rig) line(d float64) {
	r.p.Rwy = "31"
	r.s.Own.pos, r.s.Own.q = r.e.F.From("31", -d, 0), nil
	r.run(4)
}

func TestRunwayClear(t *testing.T) {
	for _, c := range []struct {
		say string
		ok  bool
	}{
		{"Colt 1-1, runway is clear", true},
		{"Tower, Colt 1-1, there is nobody on the runway", true},
		{"Colt 1-1, negative, no traffic on the runway", true},
		{"runway one three is clear of traffic, Colt 1-1", true},
		{"Colt 1-1, the runway looks empty", true},
		{"Colt 1-1, is the runway clear", false},
		{"Colt 1-1, holding position, will report runway clear", false},
		{"Colt 1-1, runway is not clear", false},
	} {
		r := newRig(t, "hold")
		r.p.Rwy = "31"
		g := r.park("g", "Su-25", 900, 5)
		r.keep(3, g)
		r.hear("Batumi Tower, Colt 1-1, ready for departure")
		r.want("on the runway, report runway clear")
		r.last = ""
		r.keep(8, g)
		r.hear(c.say)
		r.keep(2, g)
		if strings.Contains(r.last, "parking") {
			t.Errorf("%q : %q", c.say, r.last)
		}
		if got := strings.Contains(r.last, "line up and wait") || strings.Contains(r.last, "cleared for takeoff"); got != c.ok {
			t.Errorf("%q : %q", c.say, r.last)
		}
	}
	// An aircraft rolling on the runway always counts.
	r := newRig(t, "hold")
	r.p.Rwy = "31"
	x := 900.0
	g := func() {
		r.put("g", "Su-25", "", r.e.F.From("31", -x, 0), r.e.F.ElevFt+6, 20, r.e.F.RwyHdg("31"))
		x += 10
	}
	r.keep(3, g)
	r.hear("Batumi Tower, Colt 1-1, ready for departure")
	r.last = ""
	r.hear("Colt 1-1, runway is clear")
	if strings.Contains(r.last, "line up") || strings.Contains(r.last, "cleared") {
		t.Error("runway given in front of a rolling aircraft: ", r.last)
	}
}

// Ramat David, on 27/12: two aircraft of the same type stopped at the threshold with the pilot.
func TestLineUpTogether(t *testing.T) {
	for _, c := range []struct {
		say, typ string
		at       float64
		ok       bool
	}{
		{"Batumi Tower, Colt 1-1, three ships request line up", "FA-18C_hornet", 60, true},
		{"Batumi Tower, Colt 1-1, request line up", "FA-18C_hornet", 60, true},
		{"Batumi Tower, Colt 1-1, request line up", "FA-18C_hornet", 900, false},
		{"Batumi Tower, Colt 1-1, request line up", "Su-25", 60, false},
	} {
		r := newRig(t, "hold")
		r.line(30)
		a, b := r.park("a", c.typ, c.at, 12), r.park("b", c.typ, c.at-20, -12)
		r.keep(3, a, b)
		r.last = ""
		r.hear(c.say)
		if c.ok && len(r.e.others(r.p)) != 0 {
			t.Errorf("%q: the companion still counts", c.say)
		}
		if got := !strings.Contains(r.last, "traffic"); got != c.ok {
			t.Errorf("%q, %s at %.0f m: %q", c.say, c.typ, c.at, r.last)
		}
	}
	r := newRig(t, "hold")
	r.hear("Batumi Tower, Colt 1-1, 3 ships, ready for departure")
	if r.p.Flight != 3 {
		t.Error("flight of three not understood")
	}
}

// A flying aircraft that stops dead is no longer there; a parked aircraft is.
func TestFrozenPlane(t *testing.T) {
	tr, now := newTraffic(batumi), time.Unix(1e9, 0)
	put := func(id string, d float64) {
		la, lo := batumi.Geo(batumi.From("13", d, 0))
		tr.Put(Obs{ID: id, Type: "F-16C_50", Lat: la, Lon: lo, AltM: 3400, AGLm: -1}, now)
	}
	d := 9000.0
	step := func(sec int, v float64) {
		for ; sec > 0; sec-- {
			d -= v
			now = now.Add(time.Second)
			put("vol", d)
			put("fixe", 20000)
		}
	}
	step(10, 150)
	if len(tr.List()) != 2 {
		t.Fatal("two aircraft expected")
	}
	step(10, 0)
	if len(tr.List()) != 2 {
		t.Error("removed too early: a short dropout erases nobody")
	}
	step(10, 0)
	if l := tr.List(); len(l) != 1 || l[0].ID != "fixe" {
		t.Error("the frozen aircraft still counts")
	}
	step(2, 150)
	if len(tr.List()) != 2 {
		t.Error("the aircraft that moves again must come back")
	}
}

func TestRunwayClearFrench(t *testing.T) {
	for _, s := range []string{"la piste est libre", "il n'y a personne sur la piste"} {
		e := newEngine(batumi)
		e.French = true
		if got := e.english(s); !strings.Contains(got, "runway is clear") {
			t.Errorf("%q -> %q", s, got)
		}
	}
}

// On 27/12: with the copilot off, it still announced the transition.
func TestCopilotMute(t *testing.T) {
	for _, mode := range []string{"", copAll} {
		a := &App{}
		a.cfg.Copilot, a.cfg.Transit = mode, true
		if got := a.remindsTransition(); got != (mode != "") {
			t.Errorf("copilot %q: reminder %v", mode, got)
		}
	}
}
