package atc_test

import (
	"slices"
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

// chatRun runs the traffic and returns what was said, position included.
func chatRun(r *simkit.Rig, sec int) (said []string) {
	for i := 0; i < sec; i++ {
		r.Run(1)
		for _, k := range r.E.Banter.Chatter(false, nil) {
			for _, x := range k.Lines {
				said = append(said, k.Svc+" | "+x.Who+" : "+x.Text)
			}
		}
	}
	return
}

// inOrder checks that these phrases are said in this order, only once.
func inOrder(t *testing.T, said []string, want ...string) {
	t.Helper()
	t.Log("\n" + strings.Join(said, "\n"))
	i := 0
	for _, w := range want {
		j := slices.IndexFunc(said[i:], func(s string) bool { return strings.Contains(s, w) })
		if j < 0 {
			t.Fatalf("missing %q", w)
		}
		i += j + 1
	}
	seen := map[string]bool{}
	for _, s := range said {
		if seen[s] {
			t.Errorf("repeated: %s", s)
		}
		seen[s] = true
	}
}

func TestChatterArrival(t *testing.T) {
	for _, fr := range []bool{false, true} {
		r := simkit.NewRig(t, "parking")
		r.E.French = fr
		f, rwy := r.S.F, r.S.F.ArrCalm
		r.S.Npc("F-16C_50", f.From(rwy, 22*geo.Nm, 2*geo.Nm), 6000, 300, append([]sim.Wp{{P: f.From(rwy, 7*geo.Nm, 0), Alt: 2200, Spd: 220, Tag: ""}}, r.S.NpcLand(5*geo.Nm)...)...)
		said := chatRun(r, 800)
		if fr {
			inOrder(t, said, "pour atterrissage", "identifié", "contact Batoumi Tour", "finale", "autorisé atterrissage", "piste dégagée", "roulez au parking")
			continue
		}
		inOrder(t, said, "inbound for landing", "identified", "contact Batumi Tower", "final runway", "cleared to land", "runway vacated", "taxi to parking")
	}
}

// A departure: ground, tower, then approach, each on its own frequency.
func TestChatterDeparture(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.S.Own.Pos = r.S.Own.Pos.Add(geo.Vec{X: 4000, Y: 4000})
	f := r.S.F
	_, dep := r.E.Runways()
	hold := f.HoldPos(dep)
	d, c := f.Rel(dep, hold)
	n := r.S.Npc("F-16C_50", f.From(dep, d-1500, c*2.5), 0, 0, sim.Wp{P: f.From(dep, d, c*2.5), Alt: 0, Spd: 18, Tag: ""}, sim.Wp{P: hold, Alt: 0, Spd: 12, Tag: ""}, sim.Wp{P: f.From(dep, -60, 0), Alt: 0, Spd: 10, Tag: ""},
		sim.Wp{P: f.From(dep, -1500, 0), Alt: 0, Spd: 150, Tag: ""}, sim.Wp{P: f.From(dep, -8*geo.Nm, 0), Alt: 5000, Spd: 280, Tag: ""}, sim.Wp{P: f.From(dep, -30*geo.Nm, 0), Alt: 9000, Spd: 300, Tag: ""})
	n.Gnd, n.Wait = true, 5
	said := chatRun(r, 800)
	inOrder(t, said, "request taxi", "taxi to", "ready for departure", "cleared for takeoff", "contact Batumi Approach", "airborne", "leaving the zone", "frequency change approved")
	if n := strings.Count(strings.Join(said, "\n"), "wind"); n != 1 {
		t.Error("takeoff clearances:", n)
	}
}

// A parked aircraft has not moved because the runway in use changes: it does not call yet.
func TestChatterParkedOtherRunway(t *testing.T) {
	f := geo.FieldNamed("Nevada", "Nellis")
	now := time.Unix(1e9, 0)
	e := atc.New(f)
	e.Now = func() time.Time { return now }
	e.Out = func(*model.Pilot, string) {}
	e.Pilot("own", "Colt 1-1")
	e.Tr.SeesOthers = true
	stand := f.Parking
	put := func(id string, east, gs float64) {
		lat, lon := f.Geo(stand.Add(geo.Vec{X: east, Y: 0}))
		o := traffic.Obs{ID: id, Type: "F-16C_50", Side: "blue", Lat: lat, Lon: lon, AltM: f.ElevFt * geo.Ft, AGLm: 1}
		if id == "me" {
			e.Tr.SetOwn(o, now)
		} else {
			e.Tr.Put(o, now)
		}
	}
	// step moves the aircraft for a second and returns what is said about it.
	east := 0.0
	step := func(gs float64) (said []string) {
		now = now.Add(time.Second)
		east += gs * geo.Kt
		put("me", -500, 0)
		put("x", east, gs)
		for _, k := range e.Banter.Chatter(false, nil) {
			for _, x := range k.Lines {
				said = append(said, x.Text)
			}
		}
		return
	}
	for range 5 {
		step(0)
	}
	e.Strips.SetStrip(f.Strips[1])
	if e.F != f.Strips[1] {
		t.Fatal("same runway")
	}
	for east < 25 {
		if l := step(8); len(l) > 0 {
			t.Fatalf("calls after %.0f m: %q", east, l)
		}
	}
	var said []string
	for range 10 {
		said = append(said, step(8)...)
	}
	if !strings.Contains(strings.Join(said, " "), "taxi") {
		t.Error("never asks to taxi:", said)
	}
}

// Nothing is said about a transiting aircraft, an enemy or a player.
func TestChatterQuiet(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	f, rwy := r.S.F, r.S.F.ArrCalm
	r.S.Npc("F-15C", f.From(rwy, 28*geo.Nm, 0), 24000, 450, sim.Wp{P: f.From(rwy, -40*geo.Nm, 0), Alt: 24000, Spd: 450, Tag: ""})
	r.S.Npc("Su-27", f.From(rwy, 15*geo.Nm, 0), 5000, 280, r.S.NpcLand(5*geo.Nm)...).Side = "Enemies"
	if said := chatRun(r, 500); len(said) > 0 {
		t.Error(said)
	}
	r = simkit.NewRig(t, "parking")
	r.S.Scenario("final")
	for i := 0; i < 200; i++ {
		r.Run(1)
		if l := r.E.Banter.Chatter(false, func(*traffic.Track) bool { return true }); len(l) > 0 {
			t.Fatal("spoke for a player:", l[0].Lines)
		}
	}
}
