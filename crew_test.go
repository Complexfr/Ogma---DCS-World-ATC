package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

type crewRig struct {
	t   *testing.T
	a   *App
	now time.Time
	n   int
}

func newCrewRig(t *testing.T, place string) *crewRig {
	c := &crewRig{t: t, a: newApp(t.TempDir()), now: time.Now()}
	c.a.e.Now = func() time.Time { return c.now }
	c.a.sim.Place(place)
	c.run(3)
	return c
}

func (c *crewRig) run(sec int) {
	for i := range sec * 4 {
		c.now = c.now.Add(250 * time.Millisecond)
		c.a.sim.Step(0.25, c.a.e.Pilots["own"])
		c.a.sim.Feed(c.a.e, c.now)
		if i%4 == 0 {
			c.a.e.Tick()
			for len(c.a.speech) > 0 {
				<-c.a.speech
			}
			c.a.copilotTick(c.now)
			c.a.marshalTick(c.now)
		}
	}
}

func (c *crewRig) say(s string) string {
	c.n = len(c.a.log)
	c.a.hear(s, "")
	return c.heard()
}

func (c *crewRig) heard() string {
	var l []string
	for _, x := range c.a.log[c.n:] {
		l = append(l, x.Who+": "+x.Text)
	}
	return strings.Join(l, "\n")
}

func (c *crewRig) want(got, sub string) {
	c.t.Helper()
	if !strings.Contains(got, sub) {
		c.t.Errorf("%q sans %q", got, sub)
	}
}

func TestChecklists(t *testing.T) {
	for _, p := range parseChecks(checkText) {
		for _, l := range p.lists {
			for _, i := range l.Items {
				if i.En == "" || i.EnOK == "" || i.Fr == "" || i.FrOK == "" || l.Fr == "" {
					t.Errorf("%v %s : %+v", p.planes, l.ID, i)
				}
			}
		}
	}
	c := newCrewRig(t, "parking")
	c.a.sim.Own.typ = "FA-18C_hornet"
	c.run(1)
	c.want(c.say("before takeoff checklist"), "Canopy, closed")
	c.want(c.say("closed"), "Ejection seat, armed")
	if s := c.say("Batumi Ground, Colt 1-1, request taxi"); !strings.Contains(s, "atc: ") {
		t.Error("la demande n'est pas partie :", s)
	}
	for range 7 {
		c.say("checked")
	}
	c.want(c.heard(), "checklist complete")
	c.want(c.say("landing checklist"), "Master arm")
	c.want(c.say("cancel checklist"), "cancelled")
}

func TestCopilotFlight(t *testing.T) {
	c := newCrewRig(t, "parking")
	c.want(c.say("copilot, take the radio"), "I have the radio")
	c.want(c.say("copilot, request startup"), "Colt 1-1, request")
	c.run(20)
	c.want(c.heard(), "start-up approved")
	c.want(c.say("Copilot request taxi"), "taxi to")
	at := c.n
	for i := 0; i < 1200 && c.a.own().Phase != phDep; i++ {
		c.run(1)
	}
	c.say("copilot, request vectors for visual approach")
	for i := 0; i < 2400 && !(c.a.own().Phase == phNew && c.a.e.Tr.Own.Ground); i++ {
		c.run(1)
	}
	c.n = at
	fmt.Println(c.heard())
	for _, s := range []string{"cleared for takeoff", "cleared for takeoff, Colt", "cleared to land", "taxi to parking"} {
		c.want(c.heard(), s)
	}
	c.want(c.say("copilot, my radio"), "Your radio")
	c.want(c.say("copilot, blue banana sandwich"), "Say again")
}

func TestChief(t *testing.T) {
	c := newCrewRig(t, "parking")
	c.want(c.say("Crew chief, ready to start engine one"), "clear to start engine one")
	c.want(c.say("chief, remove the chocks"), "Chocks removed")
	c.want(c.say("ground crew, request pushback"), "No tug")
	s := c.a.e.Tr.Own.Pos
	c.a.own().stand = &s
	c.a.sim.Own.pos = s.Add(Vec{-300, 0})
	c.run(1)
	c.want(c.say("chief, guide me to parking"), "in sight")
	o := c.a.sim.Own
	for range 60 {
		c.a.sim.Own.pos = c.a.sim.Own.pos.Add(Vec{6, 0})
		c.run(1)
	}
	_ = o
	c.want(c.heard(), "Stop. Set the parking brake")
	t.Log(c.heard())
}

func TestMissions(t *testing.T) {
	r := newRig(t, "far")
	r.e.Missions = true
	for _, k := range []string{"rescue", "ferry", "passenger", "reconnaissance"} {
		r.e.Mission = nil
		r.side1(svcAwacs, "Magic, Colt 1-1, request "+k+" tasking", "say if you accept")
		m := r.e.Mission
		r.side1(svcAwacs, "Colt 1-1, accept", "tasking confirmed")
		for range 2 {
			at := Vec{}
			switch {
			case m.From != nil && m.Step == 1:
				at = r.e.fieldPos(m.From)
			case m.Dest != nil:
				at = r.e.fieldPos(m.Dest)
			default:
				at = m.pos(r.e)
			}
			done := r.said("complete")
			for range 170 {
				lat, lon := r.e.F.Geo(at)
				agl := 600.0
				if m.Dest != nil {
					agl = 0
				}
				r.now = r.now.Add(time.Second)
				r.e.Tr.Own = nil
				r.e.Tr.SetOwn(Obs{ID: "1", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: 300, AGLm: agl}, r.now)
				r.e.Tr.Own.Ground = agl == 0
				r.e.missionTick(r.e.sidePilot(svcAwacs), r.now.Sub(r.e.sidePilot(svcAwacs).lastAt) > 5*time.Second)
				if done() {
					break
				}
			}
			if done() {
				break
			}
		}
		if r.e.Mission != nil {
			t.Errorf("%s : pas terminée, %+v", k, r.e.Mission)
		}
	}
	r.e.Missions = false
	r.side1(svcAwacs, "Magic, Colt 1-1, request tasking", "no tasking")
}
