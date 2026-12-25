package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Plusieurs joueurs au même terrain, chacun avec son moteur, comme en mode
// Partagé. La piste ne doit jamais être donnée à deux avions à la fois.

type player struct {
	name string
	e    *Engine
	s    *Sim
	p    *Pilot
	said map[string]time.Time
	land int
	deps int
}

func manyPilots(t *testing.T, seed int64, f *Airfield, n int, minutes float64) (landed, deps int) {
	r := rand.New(rand.NewSource(seed))
	now := time.Unix(1e9, 0)
	var pl []*player
	var log []string
	note := func(s string) {
		log = append(log, fmt.Sprintf("%5.0fs %s", now.Sub(time.Unix(1e9, 0)).Seconds(), s))
	}
	fault := func(s string) {
		t.Errorf("graine %d, %s : %s\n   %s", seed, f.Name, s, strings.Join(log[max(0, len(log)-14):], "\n   "))
	}
	wd, wk := r.Float64()*360, r.Float64()*15
	for i := 0; i < n; i++ {
		x := &player{name: []string{"Colt", "Viper", "Enfield", "Uzi", "Dodge", "Ford", "Chevy", "Hawg"}[i%8] + fmt.Sprintf(" %d-1", i+1), e: newEngine(f), s: newSim(f), said: map[string]time.Time{}}
		x.s.Place([]string{"parking", "inbound", "far", "parking"}[r.Intn(4)])
		x.s.Own.id = fmt.Sprint("x", i)
		x.s.Own.pos = x.s.Own.pos.Add(Vec{float64(r.Intn(5)-2) * 60, float64(i) * 45}.Mul(map[bool]float64{true: 1, false: 40}[x.s.Own.gnd]))
		x.p = x.e.Pilot("own", x.name)
		x.e.Now = func() time.Time { return now }
		pl = append(pl, x)
	}
	var peers []*Engine
	for _, x := range pl {
		peers = append(peers, x.e)
	}
	on := func(x *player) *Track {
		if o := x.e.Tr.Own; o != nil && o.onRunway(f) {
			return o
		}
		return nil
	}
	for _, x := range pl {
		x.e.Peers = peers
		x.e.Out = func(p *Pilot, s string) {
			note("ATC   " + s)
			if m := badText.FindString(s); m != "" {
				fault("texte : " + m)
			}
			if !strings.Contains(s, "cleared for takeoff") && !strings.Contains(s, "cleared to land") && !strings.Contains(s, "line up and wait") {
				return
			}
			for _, y := range pl {
				if y == x {
					continue
				}
				o := on(y)
				if d, c := f.Rel(x.p.Rwy, y.e.Tr.Own.Pos); strings.Contains(s, "takeoff") && math.Abs(d) < 5*nm {
					note(fmt.Sprintf("      %s %s piste %s L=%.2f d=%.2f c=%.0f agl=%.0f gs=%.0f sol=%v trk=%.0f", y.name, y.p.Phase, y.p.Rwy, f.Length/nm, d/nm, c, y.e.Tr.Own.agl(f), y.e.Tr.Own.GS, y.e.Tr.Own.Ground, y.e.Tr.Own.Trk))
				}
				if y.p.Phase == phTakeoff && y.e.Tr.Own.Ground && (o == nil || o.GS < 40) {
					fault("piste donnée à " + x.name + " alors que " + y.name + " est autorisé à décoller")
				}
				if o != nil && o.GS < 40 && y.p.Phase != phNew && !strings.Contains(s, "line up") {
					fault("piste donnée à " + x.name + ", occupée par " + y.name + " " + y.p.Phase)
				}
				if !strings.Contains(s, "cleared to land") {
					if l, d := y.e.Tr.Own.Leg(f, x.p.Rwy); l == "final" && y.e.Tr.Own.eta(d) < 45 {
						fault(fmt.Sprintf("%s autorisé devant %s en finale à %.1f milles", x.name, y.name, d/nm))
					}
				}
			}
		}
	}
	say := func(x *player, key, s string, every float64) {
		if at, ok := x.said[key]; ok && now.Sub(at).Seconds() < every {
			return
		}
		x.said[key] = now
		note(x.name + " : " + s)
		x.e.Hear(x.p, x.name+", "+s)
	}
	together := map[string]bool{}
	for i := 0; i < int(minutes*240); i++ {
		now = now.Add(250 * time.Millisecond)
		for _, x := range pl {
			x.s.Step(0.25, x.p)
		}
		if i%4 != 0 {
			continue
		}
		for _, x := range pl {
			x.e.Tr.SeesOthers = true
			x.e.WindDir, x.e.WindKt, x.e.WindOK, x.e.QNH = wd, wk, true, 1015
			for _, y := range pl {
				o := y.s.Own.obs(f)
				o.Side, o.Pilot = "Allies", y.name
				if y == x {
					x.e.Tr.SetOwn(o, now)
				} else {
					x.e.Tr.Put(o, now)
				}
			}
		}
		if i < 12 {
			continue
		}
		for _, x := range pl {
			x.e.Tick()
			o := x.e.Tr.Own
			l, d := o.Leg(f, x.p.Rwy)
			switch {
			case o.Ground && x.p.Phase == phNew && len(x.s.Own.q) == 0 && !o.onRunway(f):
				if r.Intn(30) == 0 {
					say(x, "taxi", "request taxi", 120)
				}
			case o.Ground && (x.p.Phase == phTaxi || x.p.Phase == phHold) && len(x.s.Own.q) == 0:
				say(x, "ready", "holding short, ready for departure", 90)
			case x.p.Phase == phDep && !o.Ground && o.Pos.Sub(f.Center()).Len() > 4*nm:
				x.deps++
				x.p.Phase = phInbound
				say(x, "inbound", "inbound for landing", 60)
			case !o.Ground && !x.p.contacted:
				say(x, "inbound", "inbound for landing", 60)
			case x.p.Phase == phInbound && l == "downwind":
				say(x, "downwind", "downwind", 150)
			case (x.p.Phase == phInbound || x.p.Phase == phPattern) && l == "final" && d < 3.5*nm:
				say(x, "final", "on final, gear down", 60)
			case x.p.Phase == phRollout && !o.onRunway(f):
				x.land++
				say(x, "vacated", "runway vacated", 30)
			}
		}
		for a, x := range pl {
			for _, y := range pl[a+1:] {
				p, q := on(x), on(y)
				if p != nil && q != nil && p.Pos.Sub(q.Pos).Len() < 600 && math.Max(p.GS, q.GS) > 60 && x.p.Phase != phLineup && y.p.Phase != phLineup && x.p.Phase != phNew && y.p.Phase != phNew && !together[x.name+y.name] {
					together[x.name+y.name] = true
					fault(fmt.Sprintf("%s (%s) et %s (%s) ensemble sur la piste", x.name, x.p.Phase, y.name, y.p.Phase))
				}
			}
		}
	}
	for _, x := range pl {
		landed, deps = landed+x.land, deps+x.deps
	}
	if os.Getenv("OGMA_LOG") != "" {
		fmt.Println(strings.Join(log, "\n"))
	}
	return
}

func TestManyPilots(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("OGMA_STRESS"))
	base, _ := strconv.Atoi(os.Getenv("OGMA_SEED"))
	land, dep := 0, 0
	for i := base; i < base+max(1, n)*4; i++ {
		f := batumi
		if i%2 == 1 {
			f = fields[(i*37)%len(fields)]
		}
		a, b := manyPilots(t, int64(i), f, 2+i%5, 25)
		land, dep = land+a, dep+b
	}
	t.Logf("%d atterrissages, %d départs", land, dep)
	if land == 0 || dep == 0 {
		t.Error("personne ne vole")
	}
}
