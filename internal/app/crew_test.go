package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ogma/assets"
	"ogma/internal/app/radio"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
)

type crewRig struct {
	t   *testing.T
	a   *App
	now time.Time
	n   int
}

func newCrewRig(t *testing.T, place string) *crewRig {
	c := &crewRig{t: t, a: newApp(t.TempDir()), now: time.Now()}
	c.a.E.Now = func() time.Time { return c.now }
	c.a.Sim.Place(place)
	c.run(3)
	return c
}

func (c *crewRig) run(sec int) {
	for i := range sec * 4 {
		c.now = c.now.Add(250 * time.Millisecond)
		c.a.Sim.Step(0.25, c.a.E.Pilots["own"])
		c.a.Sim.Feed(c.a.E, c.now)
		if i%4 == 0 {
			c.a.E.Tick()
			for len(c.a.Speech) > 0 {
				<-c.a.Speech
			}
			c.a.Crew.CopilotTick(c.now)
			c.a.Crew.MarshalTick(c.now)
		}
	}
}

func (c *crewRig) say(s string) string {
	c.n = len(c.a.Log)
	c.a.Voices.Hear(s, "")
	return c.heard()
}

func (c *crewRig) heard() string {
	var l []string
	for _, x := range c.a.Log[c.n:] {
		l = append(l, x.Who+": "+x.Text)
	}
	return strings.Join(l, "\n")
}

func (c *crewRig) want(got, sub string) {
	c.t.Helper()
	if !strings.Contains(got, sub) {
		c.t.Errorf("%q without %q", got, sub)
	}
}

func TestChecklists(t *testing.T) {
	for _, p := range radio.ParseChecks(assets.Checklists) {
		for _, l := range p.Lists {
			for _, i := range l.Items {
				if i.En == "" || i.EnOK == "" || i.Fr == "" || i.FrOK == "" || l.Fr == "" {
					t.Errorf("%v %s : %+v", p.Planes, l.ID, i)
				}
			}
		}
	}
	c := newCrewRig(t, "parking")
	c.a.Sim.Own.Typ = "FA-18C_hornet"
	c.run(1)
	c.want(c.say("before takeoff checklist"), "Canopy, closed")
	c.want(c.say("closed"), "Ejection seat, armed")
	if s := c.say("Batumi Ground, Colt 1-1, request taxi"); !strings.Contains(s, "atc: ") {
		t.Error("the request was not sent:", s)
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
	for i := 0; i < 1200 && c.a.Own().Phase != model.PhDep; i++ {
		c.run(1)
	}
	c.say("copilot, request vectors for visual approach")
	for i := 0; i < 2400 && !(c.a.Own().Phase == model.PhNew && c.a.E.Tr.Own.Ground); i++ {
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
	s := c.a.E.Tr.Own.Pos
	c.a.Own().Stand = &s
	c.a.Sim.Own.Pos = s.Add(geo.Vec{X: -300, Y: 0})
	c.run(1)
	c.want(c.say("chief, guide me to parking"), "in sight")
	o := c.a.Sim.Own
	for range 60 {
		c.a.Sim.Own.Pos = c.a.Sim.Own.Pos.Add(geo.Vec{X: 6, Y: 0})
		c.run(1)
	}
	_ = o
	c.want(c.heard(), "Stop. Set the parking brake")
	t.Log(c.heard())
}
