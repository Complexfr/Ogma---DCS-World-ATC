package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit/simkit"
)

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
		r := simkit.NewRig(t, "hold")
		r.P.Rwy = "31"
		g := r.Park("g", "Su-25", 900, 5)
		r.Keep(3, g)
		r.Hear("Batumi Tower, Colt 1-1, ready for departure")
		r.Want("on the runway, report runway clear")
		r.Last = ""
		r.Keep(8, g)
		r.Hear(c.say)
		r.Keep(2, g)
		if strings.Contains(r.Last, "parking") {
			t.Errorf("%q : %q", c.say, r.Last)
		}
		if got := strings.Contains(r.Last, "line up and wait") || strings.Contains(r.Last, "cleared for takeoff"); got != c.ok {
			t.Errorf("%q : %q", c.say, r.Last)
		}
	}
	// An aircraft rolling on the runway always counts.
	r := simkit.NewRig(t, "hold")
	r.P.Rwy = "31"
	x := 900.0
	g := func() {
		r.Put("g", "Su-25", "", r.E.F.From("31", -x, 0), r.E.F.ElevFt+6, 20, r.E.F.RwyHdg("31"))
		x += 10
	}
	r.Keep(3, g)
	r.Hear("Batumi Tower, Colt 1-1, ready for departure")
	r.Last = ""
	r.Hear("Colt 1-1, runway is clear")
	if strings.Contains(r.Last, "line up") || strings.Contains(r.Last, "cleared") {
		t.Error("runway given in front of a rolling aircraft: ", r.Last)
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
		r := simkit.NewRig(t, "hold")
		r.Line(30)
		a, b := r.Park("a", c.typ, c.at, 12), r.Park("b", c.typ, c.at-20, -12)
		r.Keep(3, a, b)
		r.Last = ""
		r.Hear(c.say)
		if c.ok && len(r.E.Others(r.P)) != 0 {
			t.Errorf("%q: the companion still counts", c.say)
		}
		if got := !strings.Contains(r.Last, "traffic"); got != c.ok {
			t.Errorf("%q, %s at %.0f m: %q", c.say, c.typ, c.at, r.Last)
		}
	}
	r := simkit.NewRig(t, "hold")
	r.Hear("Batumi Tower, Colt 1-1, 3 ships, ready for departure")
	if r.P.Flight != 3 {
		t.Error("flight of three not understood")
	}
}

// An aircraft the pilot has said is not on the runway stays ignored after a change of
// runway: it has not moved.
func TestRunwayClearOtherRunway(t *testing.T) {
	f, now := geo.FieldNamed("Nevada", "Nellis"), time.Unix(1e9, 0)
	e := atc.New(f)
	e.Now = func() time.Time { return now }
	lat, lon := f.Geo(geo.Vec{})
	e.Tr.Put(traffic.Obs{ID: "x", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: f.ElevFt * geo.Ft, AGLm: 1}, now)
	p := e.Pilot("own", "Colt 1-1")
	p.Gone = map[string]geo.Vec{"x": e.Tr.Others["x"].Pos}
	for _, s := range []*geo.Airfield{f.Strips[1], f.Strips[0]} {
		if e.Strips.SetStrip(s); e.F != s {
			t.Fatal("runway not changed")
		}
		if l := e.Others(p); len(l) > 0 {
			t.Error("the aircraft counts again")
		}
	}
}
