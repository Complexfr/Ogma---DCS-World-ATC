package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// chatRun fait vivre le trafic et rend ce qui s'est dit, position comprise.
func chatRun(r *rig, sec int) (said []string) {
	for i := 0; i < sec; i++ {
		r.run(1)
		for _, k := range r.e.chatter(false, nil) {
			for _, x := range k.Lines {
				said = append(said, k.Svc+" | "+x.Who+" : "+x.Text)
			}
		}
	}
	return
}

// inOrder vérifie que ces phrases sont dites dans cet ordre, une seule fois.
func inOrder(t *testing.T, said []string, want ...string) {
	t.Helper()
	t.Log("\n" + strings.Join(said, "\n"))
	i := 0
	for _, w := range want {
		j := slices.IndexFunc(said[i:], func(s string) bool { return strings.Contains(s, w) })
		if j < 0 {
			t.Fatalf("manque %q", w)
		}
		i += j + 1
	}
	seen := map[string]bool{}
	for _, s := range said {
		if seen[s] {
			t.Errorf("répété : %s", s)
		}
		seen[s] = true
	}
}

func TestChatterArrival(t *testing.T) {
	for _, fr := range []bool{false, true} {
		r := newRig(t, "parking")
		r.e.French = fr
		f, rwy := r.s.F, r.s.F.ArrCalm
		r.s.npc("F-16C_50", f.From(rwy, 22*nm, 2*nm), 6000, 300, append([]wp{{f.From(rwy, 7*nm, 0), 2200, 220, ""}}, r.s.npcLand(5*nm)...)...)
		said := chatRun(r, 800)
		if fr {
			inOrder(t, said, "pour atterrissage", "identifié", "contact Batoumi Tour", "finale", "autorisé atterrissage", "piste dégagée", "roulez au parking")
			continue
		}
		inOrder(t, said, "inbound for landing", "identified", "contact Batumi Tower", "final runway", "cleared to land", "runway vacated", "taxi to parking")
	}
}

// Un départ : sol, tour, puis approche, chacun sur sa fréquence.
func TestChatterDeparture(t *testing.T) {
	r := newRig(t, "parking")
	r.s.Own.pos = r.s.Own.pos.Add(Vec{4000, 4000})
	f := r.s.F
	_, dep := r.e.Runways()
	hold := f.HoldPos(dep)
	d, c := f.Rel(dep, hold)
	n := r.s.npc("F-16C_50", f.From(dep, d-1500, c*2.5), 0, 0, wp{f.From(dep, d, c*2.5), 0, 18, ""}, wp{hold, 0, 12, ""}, wp{f.From(dep, -60, 0), 0, 10, ""},
		wp{f.From(dep, -1500, 0), 0, 150, ""}, wp{f.From(dep, -8*nm, 0), 5000, 280, ""}, wp{f.From(dep, -30*nm, 0), 9000, 300, ""})
	n.gnd, n.wait = true, 5
	said := chatRun(r, 800)
	inOrder(t, said, "request taxi", "taxi to", "ready for departure", "cleared for takeoff", "contact Batumi Approach", "airborne", "leaving the zone", "frequency change approved")
	if n := strings.Count(strings.Join(said, "\n"), "wind"); n != 1 {
		t.Error("autorisations de décollage :", n)
	}
}

// Rien n'est dit d'un avion de passage, d'un ennemi ou d'un joueur.
func TestChatterQuiet(t *testing.T) {
	r := newRig(t, "parking")
	f, rwy := r.s.F, r.s.F.ArrCalm
	r.s.npc("F-15C", f.From(rwy, 28*nm, 0), 24000, 450, wp{f.From(rwy, -40*nm, 0), 24000, 450, ""})
	r.s.npc("Su-27", f.From(rwy, 15*nm, 0), 5000, 280, r.s.npcLand(5*nm)...).side = "Enemies"
	if said := chatRun(r, 500); len(said) > 0 {
		t.Error(said)
	}
	r = newRig(t, "parking")
	r.s.Scenario("final")
	for i := 0; i < 200; i++ {
		r.run(1)
		if l := r.e.chatter(false, func(*Track) bool { return true }); len(l) > 0 {
			t.Fatal("joueur doublé :", l[0].Lines)
		}
	}
}

// Tout ce que l'ambiance dit existe en français.
func TestChatterFrench(t *testing.T) {
	bad := map[string]bool{}
	for _, s := range []string{"holding point runway 13, ready for departure", "hold short runway 13, traffic on the runway", "hold short runway 13, traffic on final", "holding short runway 13",
		"runway 13, wind 120 degrees 5 knots, cleared for takeoff", "airborne", "identified, report leaving the zone", "wilco", "leaving the zone", "frequency change approved, good day",
		"20 miles south west, inbound for landing", "identified, runway 13 in use, altimeter 29.92, QNH 1013", "contact Batumi Tower, 131.0, good day", "downwind runway 13", "report final runway 13",
		"5 mile final runway 13", "continue approach runway 13, traffic on the runway", "going around", "report downwind", "runway vacated", "taxi to parking via Alpha", "request taxi"} {
		toFrench("Jedi 1-1, "+s, "Jedi 1-1", func(x string) { bad[x] = true })
	}
	if len(bad) > 0 {
		t.Error(bad)
	}
}

// Partagé : une phrase à la fois, sur la bonne fréquence, et place aux joueurs.
func TestAirTalk(t *testing.T) {
	r := newRig(t, "parking")
	r.s.Scenario("final")
	now := time.Now()
	r.e.Now = func() time.Time { return now }
	a := &App{e: r.e, cfg: defaults(), player: "Moi"}
	n := &srsNet{stop: make(chan struct{}), queue: map[float64]chan func(){}}
	s := &Shared{a: a, net: n, seats: map[string]*seat{}, vote: election{role: roleATC}}
	a.sh = s
	k := &Talk{F: r.e.F, Svc: svcTower, At: now, Lines: []Line{{Who: "x", Text: "un"}, {Who: "y", Text: "deux"}}}
	s.talks = []*Talk{k}
	p := r.e.Pilots["own"]
	p.Svc, p.lastAt = svcTower, now
	s.airTalk(now)
	if len(k.Lines) != 2 {
		t.Fatal("coupe la parole au joueur")
	}
	now = now.Add(10 * time.Second)
	s.airTalk(now)
	if s.airTalk(now); len(k.Lines) != 1 {
		t.Fatal("rythme :", len(k.Lines))
	}
	now = now.Add(5 * time.Second)
	if s.airTalk(now); len(k.Lines) != 0 {
		t.Fatal("suite perdue")
	}
	// Entre amis : le message part à tous, sur la fréquence de la position.
	s.grp = &friends{}
	s.talks = []*Talk{{F: r.e.F, Svc: svcGround, At: now, Lines: []Line{{Who: "Batumi Ground", Text: "Jedi 1-1, taxi", Voice: 3}}}}
	s.airTalk(now)
	if len(s.grp.out) != 1 || fmt.Sprint(s.grp.out[0].F) != fmt.Sprint(r.e.F.Freqs(svcGround)) {
		t.Error("groupe :", s.grp.out)
	}
}

func TestVoices(t *testing.T) {
	e := newEngine(batumi)
	seen := map[int]string{}
	for _, svc := range []string{svcTower, svcGround, svcApproach, "atis"} {
		v := e.voiceOf(&Pilot{Svc: svc})
		if seen[v] != "" {
			t.Errorf("%s et %s ont la même voix", svc, seen[v])
		}
		seen[v] = svc
	}
}
