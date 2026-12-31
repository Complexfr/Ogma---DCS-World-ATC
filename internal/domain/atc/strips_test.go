package atc_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit/simkit"
)

func TestStrips(t *testing.T) {
	multi := 0
	for _, f := range geo.Fields {
		for _, s := range f.Strips {
			if s.Main() != f || geo.ZoneOf[s] == nil || len(f.Strips) > 1 && s.Length < 450 {
				t.Error(f.Name, s.RwyA)
			}
			if len(f.Strips) > 1 {
				// The runway name follows its magnetic heading.
				var n float64
				for _, c := range s.RwyA[:2] {
					n = n*10 + float64(c-'0')
				}
				if x := math.Abs(geo.AngDiff(s.Course-s.MagVar, n*10)); x > 20 {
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
	t.Log(len(geo.Fields), "airfields,", multi, "with several runways")

	f := geo.FieldNamed("Nevada", "Nellis")
	r := &simkit.Rig{T: t, E: atc.New(f), S: sim.New(f), Now: time.Unix(1e9, 0)}
	r.E.Now = func() time.Time { return r.Now }
	r.E.Out = func(p *model.Pilot, s string) { r.Last = s; r.Out = append(r.Out, s) }
	r.P = r.E.Pilot("own", "Colt 1-1")
	put := func(rwy string, d float64) {
		s := f.StripOf(rwy)
		for i := 3; i >= 0; i-- {
			la, lo := s.Geo(s.From(rwy, d+float64(i)*70, 0))
			r.Now = r.Now.Add(time.Second)
			r.E.Tr.SetOwn(traffic.Obs{ID: "me", Type: "F-16C_50", Lat: la, Lon: lo, AltM: s.ElevFt*geo.Ft + d*0.05, AGLm: d * 0.05}, r.Now)
		}
	}
	put("21L", 9*geo.Nm)
	r.E.Hear(r.P, "Nellis Tower, Colt 1-1, 9 miles, request straight in runway 21 left")
	r.Want("runway 21L")
	if r.E.F == f || r.P.Rwy != "21L" {
		t.Fatal("active runway", r.E.F.RwyA, r.P.Rwy)
	}
	r.Now = r.Now.Add(30 * time.Second)
	put("21R", 2*geo.Nm)
	r.P.Phase, r.P.Kind = model.PhCleared, "stop"
	r.Now = r.Now.Add(7 * time.Second)
	put("21R", 1.9*geo.Nm)
	r.E.Tick()
	if strings.Contains(r.Last, "lined up") {
		t.Error("alert on the first pass through the centreline")
	}
	r.Now = r.Now.Add(6 * time.Second)
	put("21R", 1.7*geo.Nm)
	r.E.Tick()
	r.Want("you are lined up with runway 21R")

	// Crossing runways: an aircraft taking off on the other one blocks the departure.
	x := (*geo.Airfield)(nil)
	for _, g := range geo.Fields {
		if len(g.Strips) > 1 && g.Crosses(g.Strips[1]) && g.Strips[1].Crosses(g) {
			x = g
			break
		}
	}
	if x == nil {
		t.Fatal("no crossing pair")
	}
	e := atc.New(x)
	now := time.Unix(1e9, 0)
	e.Now = func() time.Time { return now }
	s := x.Strips[1]
	for i := 0; i < 4; i++ {
		now = now.Add(time.Second)
		la, lo := s.Geo(s.From(s.RwyA, -200-float64(i)*50, 0))
		e.Tr.Put(traffic.Obs{ID: "a", Type: "A-10C", Lat: la, Lon: lo, AltM: s.ElevFt*geo.Ft + 2, AGLm: 2}, now)
	}
	why, _ := e.Runway.TakeoffBlock(e.Pilot("own", "Colt 1-1"), x.RwyA)
	t.Log(x.Name, why)
	if !strings.Contains(why, "crossing runway") && !strings.Contains(why, "on crossing") {
		t.Error("crossing runway ignored")
	}
}

func TestNavaidPlanQueue(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.Hear("Batumi Ground, Colt 1-1, request TACAN channel")
	r.Want("TACAN channel 16 X-ray, identifier B T M")
	r.Want("I L S runway 13 110.3")
	r.E.Plans.Plan = model.FlightPlan{Dest: geo.FieldNamed("Caucase", "Kutaisi"), Level: 18000}
	r.Hear("Colt 1-1, request IFR clearance")
	r.Want("cleared to Kutaisi")
	r.Want("flight level 180")
	r = simkit.NewRig(t, "parking")
	h := geo.Batumi.HoldPos(geo.Batumi.DepCalm)
	for i, id := range []string{"a", "b"} {
		r.Put(id, "F-16C_50", "", h.Add(geo.Vec{X: float64(i) * 40, Y: 0}), 33, 0, 0)
	}
	r.Hear("Batumi Ground, Colt 1-1, request taxi")
	r.Want("number 3 for departure, expect 4 minutes delay")
	// Plausible ILS frequencies everywhere.
	n := 0
	for _, f := range geo.Fields {
		for k, x := range f.Ils {
			if n++; f.StripOf(k) == nil || !strings.HasPrefix(x, "1") || len(x) < 5 {
				t.Error(f.Name, k, x)
			}
		}
	}
	t.Log(n, "ILS")
}
