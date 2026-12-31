package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func campNew(t *testing.T, q campAsk) *Campaign {
	c, err := newCampaign(filepath.Join(t.TempDir(), "campaign.json"), q)
	if err != nil {
		t.Fatal(q, err)
	}
	return c
}

// Every campaign runs to its end, every mission gets written, and the result counts.
func TestCampaignPlays(t *testing.T) {
	same := func(s string) string { return s }
	for _, q := range []campAsk{{"Caucase", "Batumi", "FA-18C_hornet", "blue", 1, 1, 6}, {"Syrie", "Incirlik", "F-16C_50", "blue", 3, 2, 8}, {"Normandie", "", "P-51D", "blue", 1, 0, 4}, {"Nevada", "Nellis", "F-15ESE", "red", 1, 1, 6}, {"Caucase", "Kobuleti", "Ka-50_3", "red", 2, 0, 4}, {"Golfe Persique", "", "FA-18C_hornet", "blue", 1, 2, 10}} {
		if mizAll().Maps[q.Map] == nil {
			t.Fatal("map", q.Map)
		}
		if q.Base == "" {
			q.Base = campFields(q.Map, q.Plane)[0].Name
		}
		for _, how := range []string{cpOK, cpFail, cpPartial, ""} {
			c := campNew(t, q)
			kinds := map[string]int{}
			for i := 0; c.on(); i++ {
				if i > q.Len {
					t.Fatal("never ends")
				}
				a := c.target()
				b, brief, _, err := makeMiz(a, same)
				if err != nil {
					t.Fatalf("%v %s : %v", q, c.Next.Kind, err)
				}
				m := mizPart(t, b, "mission")
				kinds[c.Next.Kind]++
				if n := strings.Count(m, "Hostile "); (n > 0) != (c.Next.Foes > 0) || !strings.Contains(m, c.tag()) || c.Next.Kind == cpStrike && (strings.Count(m, `"Target 6 `+c.tag()) != 2 || strings.Contains(m, `"Range"`)) || brief == "" {
					t.Fatalf("mission %+v", c.Next)
				}
				r := how
				if r == "" {
					r = []string{cpOK, cpFail, cpPartial}[c.dice("essai", 3)]
				}
				c.Next.Made = true
				if err := c.settle(r); err != nil {
					t.Fatal(err)
				}
			}
			t.Log(q.Map, how, c.End, c.Front, len(c.Past), kinds)
			if how == cpOK && c.End != "gagnee" || how == cpFail && c.End != "perdue" {
				t.Error(q, how, c.End)
			}
			if l := loadCampaign(filepath.Dir(c.path)); l.End != c.End || len(l.Past) != len(c.Past) {
				t.Error("not saved")
			}
		}
	}
}

func TestCampaignConsequences(t *testing.T) {
	c := campNew(t, campAsk{"Caucase", "Kutaisi", "F-16C_50", "blue", 1, 1, 8})
	c.Next.Kind, c.Next.Made = cpDefend, true
	c.settle(cpFail)
	if c.Next.Kind != cpFerry && c.Next.From == "Kutaisi" {
		t.Error("airfield hit, departure unchanged")
	}
	c = campNew(t, campAsk{"Caucase", "Kutaisi", "F-16C_50", "blue", 1, 1, 8})
	c.Next.Kind = cpStrike
	n := *c
	n.Past = nil
	c.settle(cpOK)
	n.settle(cpFail)
	if c.Next.Kind != cpFerry && c.Next.Kind == n.Next.Kind && c.Next.Foes >= n.Next.Foes && n.Next.Foes > 1 {
		t.Error("the strike changes nothing:", c.Next.Foes, n.Next.Foes)
	}
	jets := c.Jets
	c.Next.Seen = campSeen{Flown: true, Lost: true}
	if c.settle(cpFail); c.Jets != jets-1 {
		t.Error("lost aircraft not counted")
	}
}

// A whole flight: takeoff, fighters destroyed, return, announcements.
func TestCampaignFlight(t *testing.T) {
	r := newRig(t, "parking")
	q := campAsk{"Caucase", "Batumi", "F-16C_50", "blue", 1, 1, 6}
	a := &App{e: r.e, cfg: defaults(), camp: campNew(t, q)}
	a.cfg.Source = "dcs"
	c := a.camp
	c.Next.Kind, c.Next.Foes, c.Next.Dist, c.Next.Made = cpDefend, 2, 40, true
	c.Next.From, c.Next.To = "Batumi", "Batumi"
	tag := c.tag()
	alive := map[string]bool{"Magic " + tag + "-1": true, "Hostile 1 " + tag + "-1": true, "Hostile 1 " + tag + "-2": true, "Arrival 1-1": true}
	fly := func(sec int, pos Vec, alt, gs float64) {
		for i := 0; i < sec; i++ {
			r.now = r.now.Add(time.Second)
			for n, ok := range alive {
				if ok {
					r.put(n, "Su-27", "", batumi.From("13", 40*nm, 0), 20000, 300, 90)
					r.e.Tr.Others[n].Pilot = n
				}
			}
			if alt >= 0 {
				la, lo := batumi.Geo(pos)
				r.e.Tr.SetOwn(Obs{ID: "own", Type: "F-16C_50", Lat: la, Lon: lo, AltM: alt*ft + 10, AGLm: alt*ft + 2}, r.now)
				r.e.Tr.Own.GS, r.e.Tr.Own.Ground = gs, alt == 0
			}
			r.e.Tr.Prune(r.now)
			a.campTick(r.now)
		}
	}
	up, down := batumi.From("13", 20*nm, 0), batumi.From("13", -1000, 0)
	fly(10, down, 0, 0)
	if c.Next.Seen.Flown || r.e.Camp == nil {
		t.Fatal("on the ground:", c.Next.Seen)
	}
	fly(40, up, 15000, 350)
	if s := r.e.Camp(r.e); !strings.Contains(s, "2 hostile fighters inbound to Batumi") {
		t.Error("mission told:", s)
	}
	alive["Hostile 1 "+tag+"-1"] = false
	fly(35, up, 15000, 350)
	if c.Next.Seen.Kills != 1 || c.Next.guess() != cpPartial {
		t.Fatalf("%+v %q", c.Next.Seen, c.Next.guess())
	}
	alive["Hostile 1 "+tag+"-2"] = false
	fly(35, up, 15000, 350)
	if c.Next.Seen.Kills != 2 || c.Next.guess() != cpOK || !strings.Contains(r.e.CampSay, "mission accomplished") {
		t.Fatalf("%+v %q %q", c.Next.Seen, c.Next.guess(), r.e.CampSay)
	}
	r.e.talks = nil
	fly(20, down, 0, 5)
	if c.Next.Seen.Landed != "Batumi" || len(r.e.talks) != 1 || !strings.Contains(r.e.talks[0].Lines[0].Text, "2 of 2 hostile fighters destroyed") {
		t.Fatalf("%+v %v", c.Next.Seen, r.e.talks)
	}
	// Mission restarted: everything starts from scratch.
	for n := range alive {
		alive[n] = true
	}
	if fly(3, down, 0, 0); c.Next.Seen != (campSeen{}) {
		t.Errorf("restart: %+v", c.Next.Seen)
	}
	// Aircraft lost in flight, the world goes on.
	fly(40, up, 15000, 350)
	fly(25, Vec{}, -1, 0)
	if !c.Next.Seen.Lost || c.Next.guess() != cpFail {
		t.Errorf("loss: %+v", c.Next.Seen)
	}
	// Mission quit abruptly: nothing is counted.
	k := campNew(t, q)
	a.camp, k.Next = k, c.Next
	k.Next.Seen, k.ID = campSeen{}, c.ID
	fly(40, up, 15000, 350)
	for n := range alive {
		alive[n] = false
	}
	fly(60, Vec{}, -1, 0)
	if s := k.Next.Seen; s.Lost || s.Kills != 0 {
		t.Errorf("mission quit: %+v", s)
	}
}

func TestCampaignFrench(t *testing.T) {
	bad := map[string]bool{}
	for _, s := range []string{"tasking, 2 hostile fighters inbound to Batumi, heading 060, 80 miles, intercept", "tasking, 1 hostile fighter on patrol, heading 060, 50 miles, clear the area", "enemy column, 6 vehicles, heading 060, 40 miles, destroy the column", "move your aircraft to Kobuleti, heading 030, 20 miles",
		"1 hostile fighter inbound to Batumi", "3 hostile fighters on patrol", "all hostile fighters destroyed, mission accomplished, return to Batumi", "enemy column destroyed", "message from operations, mission partly accomplished, 4 of 6 vehicles destroyed, 1 of 2 hostile fighters destroyed, welcome back", "mission not accomplished"} {
		toFrench("Colt 1-1, "+s, "Colt 1-1", func(x string) { bad[x] = true })
	}
	if len(bad) > 0 {
		t.Error(bad)
	}
}
