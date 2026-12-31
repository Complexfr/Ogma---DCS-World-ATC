package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestStrips(t *testing.T) {
	multi := 0
	for _, f := range fields {
		for _, s := range f.Strips {
			if s.main() != f || zoneOf[s] == nil || len(f.Strips) > 1 && s.Length < 450 {
				t.Error(f.Name, s.RwyA)
			}
			if len(f.Strips) > 1 {
				// The runway name follows its magnetic heading.
				var n float64
				for _, c := range s.RwyA[:2] {
					n = n*10 + float64(c-'0')
				}
				if x := math.Abs(angDiff(s.Course-s.MagVar, n*10)); x > 20 {
					t.Error(f.Map, f.Name, s.RwyA, "magnetic heading", s.Course-s.MagVar)
				}
				if s.Parking.Len() > 8000 {
					t.Error(f.Name, "parking at", s.Parking.Len())
				}
			}
		}
		if len(f.Strips) > 1 {
			multi++
		}
	}
	t.Log(len(fields), "airfields,", multi, "with several runways")

	f := fieldNamed("Nevada", "Nellis")
	r := &rig{t: t, e: newEngine(f), s: newSim(f), now: time.Unix(1e9, 0)}
	r.e.Now = func() time.Time { return r.now }
	r.e.Out = func(p *Pilot, s string) { r.last = s; r.out = append(r.out, s) }
	r.p = r.e.Pilot("own", "Colt 1-1")
	put := func(rwy string, d float64) {
		s := f.stripOf(rwy)
		for i := 3; i >= 0; i-- {
			la, lo := s.Geo(s.From(rwy, d+float64(i)*70, 0))
			r.now = r.now.Add(time.Second)
			r.e.Tr.SetOwn(Obs{ID: "me", Type: "F-16C_50", Lat: la, Lon: lo, AltM: s.ElevFt*ft + d*0.05, AGLm: d * 0.05}, r.now)
		}
	}
	put("21L", 9*nm)
	r.e.Hear(r.p, "Nellis Tower, Colt 1-1, 9 miles, request straight in runway 21 left")
	r.want("runway 21L")
	if r.e.F == f || r.p.Rwy != "21L" {
		t.Fatal("active runway", r.e.F.RwyA, r.p.Rwy)
	}
	r.now = r.now.Add(30 * time.Second)
	put("21R", 2*nm)
	r.p.Phase, r.p.Kind = phCleared, "stop"
	r.now = r.now.Add(7 * time.Second)
	put("21R", 1.9*nm)
	r.e.Tick()
	if strings.Contains(r.last, "lined up") {
		t.Error("alert on the first pass through the centreline")
	}
	r.now = r.now.Add(6 * time.Second)
	put("21R", 1.7*nm)
	r.e.Tick()
	r.want("you are lined up with runway 21R")

	// Crossing runways: an aircraft taking off on the other one blocks the departure.
	x := (*Airfield)(nil)
	for _, g := range fields {
		if len(g.Strips) > 1 && g.crosses(g.Strips[1]) && g.Strips[1].crosses(g) {
			x = g
			break
		}
	}
	if x == nil {
		t.Fatal("no crossing pair")
	}
	e := newEngine(x)
	now := time.Unix(1e9, 0)
	e.Now = func() time.Time { return now }
	s := x.Strips[1]
	for i := 0; i < 4; i++ {
		now = now.Add(time.Second)
		la, lo := s.Geo(s.From(s.RwyA, -200-float64(i)*50, 0))
		e.Tr.Put(Obs{ID: "a", Type: "A-10C", Lat: la, Lon: lo, AltM: s.ElevFt*ft + 2, AGLm: 2}, now)
	}
	why, _ := e.takeoffBlock(e.Pilot("own", "Colt 1-1"), x.RwyA)
	t.Log(x.Name, why)
	if !strings.Contains(why, "crossing runway") && !strings.Contains(why, "on crossing") {
		t.Error("crossing runway ignored")
	}
}

func TestNavaidPlanQueue(t *testing.T) {
	r := newRig(t, "parking")
	r.hear("Batumi Ground, Colt 1-1, request TACAN channel")
	r.want("TACAN channel 16 X-ray, identifier B T M")
	r.want("I L S runway 13 110.3")
	r.e.Plan = FlightPlan{Dest: fieldNamed("Caucase", "Kutaisi"), Level: 18000}
	r.hear("Colt 1-1, request IFR clearance")
	r.want("cleared to Kutaisi")
	r.want("flight level 180")
	r = newRig(t, "parking")
	h := batumi.HoldPos(batumi.DepCalm)
	for i, id := range []string{"a", "b"} {
		r.put(id, "F-16C_50", "", h.Add(Vec{float64(i) * 40, 0}), 33, 0, 0)
	}
	r.hear("Batumi Ground, Colt 1-1, request taxi")
	r.want("number 3 for departure, expect 4 minutes delay")
	// Plausible ILS frequencies everywhere.
	n := 0
	for _, f := range fields {
		for k, x := range f.Ils {
			if n++; f.stripOf(k) == nil || !strings.HasPrefix(x, "1") || len(x) < 5 {
				t.Error(f.Name, k, x)
			}
		}
	}
	t.Log(n, "ILS")
}
