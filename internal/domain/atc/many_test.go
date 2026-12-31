package atc_test

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

// Several players at the same airfield, each with their own engine, as in Shared
// mode. The runway must never be given to two aircraft at once.

type player struct {
	name string
	e    *atc.Engine
	s    *sim.Sim
	p    *model.Pilot
	said map[string]time.Time
	land int
	deps int
}

func manyPilots(t *testing.T, seed int64, f *geo.Airfield, n int, minutes float64) (landed, deps int) {
	r := rand.New(rand.NewSource(seed))
	now := time.Unix(1e9, 0)
	var pl []*player
	var log []string
	note := func(s string) {
		log = append(log, fmt.Sprintf("%5.0fs %s", now.Sub(time.Unix(1e9, 0)).Seconds(), s))
	}
	fault := func(s string) {
		t.Errorf("seed %d, %s: %s\n   %s", seed, f.Name, s, strings.Join(log[max(0, len(log)-14):], "\n   "))
	}
	wd, wk := r.Float64()*360, r.Float64()*15
	for i := 0; i < n; i++ {
		x := &player{name: []string{"Colt", "Viper", "Enfield", "Uzi", "Dodge", "Ford", "Chevy", "Hawg"}[i%8] + fmt.Sprintf(" %d-1", i+1), e: atc.New(f), s: sim.New(f), said: map[string]time.Time{}}
		x.s.Place([]string{"parking", "inbound", "far", "parking"}[r.Intn(4)])
		x.s.Own.ID = fmt.Sprint("x", i)
		x.s.Own.Pos = x.s.Own.Pos.Add(geo.Vec{X: float64(r.Intn(5)-2) * 60, Y: float64(i) * 45}.Mul(map[bool]float64{true: 1, false: 40}[x.s.Own.Gnd]))
		x.p = x.e.Pilot("own", x.name)
		x.e.Now = func() time.Time { return now }
		pl = append(pl, x)
	}
	var peers []*desk.State
	for _, x := range pl {
		peers = append(peers, x.e.State)
	}
	on := func(x *player) *traffic.Track {
		if o := x.e.Tr.Own; o != nil && o.OnRunway(f) {
			return o
		}
		return nil
	}
	for _, x := range pl {
		x.e.Peers = peers
		x.e.Out = func(p *model.Pilot, s string) {
			note("ATC   " + s)
			if m := testkit.BadText.FindString(s); m != "" {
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
				if d, c := f.Rel(x.p.Rwy, y.e.Tr.Own.Pos); strings.Contains(s, "takeoff") && math.Abs(d) < 5*geo.Nm {
					note(fmt.Sprintf("      %s %s piste %s L=%.2f d=%.2f c=%.0f agl=%.0f gs=%.0f sol=%v trk=%.0f", y.name, y.p.Phase, y.p.Rwy, f.Length/geo.Nm, d/geo.Nm, c, y.e.Tr.Own.Agl(f), y.e.Tr.Own.GS, y.e.Tr.Own.Ground, y.e.Tr.Own.Trk))
				}
				if y.p.Phase == model.PhTakeoff && y.e.Tr.Own.Ground && (o == nil || o.GS < 40) {
					fault("runway given to " + x.name + " alors que " + y.name + " is cleared for takeoff")
				}
				if o != nil && o.GS < 40 && y.p.Phase != model.PhNew && !strings.Contains(s, "line up") {
					fault("runway given to " + x.name + ", occupied by " + y.name + " " + y.p.Phase)
				}
				if !strings.Contains(s, "cleared to land") {
					if l, d := y.e.Tr.Own.Leg(f, x.p.Rwy); l == "final" && y.e.Tr.Own.Eta(d) < 45 {
						fault(fmt.Sprintf("%s cleared ahead of %s on a %.1f mile final", x.name, y.name, d/geo.Nm))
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
				o := y.s.Own.Obs(f)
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
			case o.Ground && x.p.Phase == model.PhNew && len(x.s.Own.Q) == 0 && !o.OnRunway(f):
				if r.Intn(30) == 0 {
					say(x, "taxi", "request taxi", 120)
				}
			case o.Ground && (x.p.Phase == model.PhTaxi || x.p.Phase == model.PhHold) && len(x.s.Own.Q) == 0:
				say(x, "ready", "holding short, ready for departure", 90)
			case x.p.Phase == model.PhDep && !o.Ground && o.Pos.Sub(f.Center()).Len() > 4*geo.Nm:
				x.deps++
				x.p.Phase = model.PhInbound
				say(x, "inbound", "inbound for landing", 60)
			case !o.Ground && !x.p.Contacted:
				say(x, "inbound", "inbound for landing", 60)
			case x.p.Phase == model.PhInbound && l == "downwind":
				say(x, "downwind", "downwind", 150)
			case (x.p.Phase == model.PhInbound || x.p.Phase == model.PhPattern) && l == "final" && d < 3.5*geo.Nm:
				say(x, "final", "on final, gear down", 60)
			case x.p.Phase == model.PhRollout && !o.OnRunway(f):
				x.land++
				say(x, "vacated", "runway vacated", 30)
			}
		}
		for a, x := range pl {
			for _, y := range pl[a+1:] {
				p, q := on(x), on(y)
				if p != nil && q != nil && p.Pos.Sub(q.Pos).Len() < 600 && math.Max(p.GS, q.GS) > 60 && x.p.Phase != model.PhLineup && y.p.Phase != model.PhLineup && x.p.Phase != model.PhNew && y.p.Phase != model.PhNew && !together[x.name+y.name] {
					together[x.name+y.name] = true
					fault(fmt.Sprintf("%s (%s) and %s (%s) on the runway together", x.name, x.p.Phase, y.name, y.p.Phase))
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
		f := geo.Batumi
		if i%2 == 1 {
			f = geo.Fields[(i*37)%len(geo.Fields)]
		}
		a, b := manyPilots(t, int64(i), f, 2+i%5, 25)
		land, dep = land+a, dep+b
	}
	t.Logf("%d landings, %d departures", land, dep)
	if land == 0 || dep == 0 {
		t.Error("nobody is flying")
	}
}
