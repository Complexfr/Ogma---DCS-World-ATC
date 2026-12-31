package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/mission"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
	"ogma/internal/testkit/simkit"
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
		if mission.MizAll().Maps[q.Map] == nil {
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
				b, brief, _, err := mission.Make(a, same)
				if err != nil {
					t.Fatalf("%v %s : %v", q, c.Next.Kind, err)
				}
				m := testkit.MizPart(t, b, "mission")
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
	r := simkit.NewRig(t, "parking")
	q := campAsk{"Caucase", "Batumi", "F-16C_50", "blue", 1, 1, 6}
	a := &App{e: r.E, cfg: defaults(), camp: campNew(t, q)}
	a.cfg.Source = "dcs"
	c := a.camp
	c.Next.Kind, c.Next.Foes, c.Next.Dist, c.Next.Made = cpDefend, 2, 40, true
	c.Next.From, c.Next.To = "Batumi", "Batumi"
	tag := c.tag()
	alive := map[string]bool{"Magic " + tag + "-1": true, "Hostile 1 " + tag + "-1": true, "Hostile 1 " + tag + "-2": true, "Arrival 1-1": true}
	fly := func(sec int, pos geo.Vec, alt, gs float64) {
		for i := 0; i < sec; i++ {
			r.Now = r.Now.Add(time.Second)
			for n, ok := range alive {
				if ok {
					r.Put(n, "Su-27", "", geo.Batumi.From("13", 40*geo.Nm, 0), 20000, 300, 90)
					r.E.Tr.Others[n].Pilot = n
				}
			}
			if alt >= 0 {
				la, lo := geo.Batumi.Geo(pos)
				r.E.Tr.SetOwn(traffic.Obs{ID: "own", Type: "F-16C_50", Lat: la, Lon: lo, AltM: alt*geo.Ft + 10, AGLm: alt*geo.Ft + 2}, r.Now)
				r.E.Tr.Own.GS, r.E.Tr.Own.Ground = gs, alt == 0
			}
			r.E.Tr.Prune(r.Now)
			a.campTick(r.Now)
		}
	}
	up, down := geo.Batumi.From("13", 20*geo.Nm, 0), geo.Batumi.From("13", -1000, 0)
	fly(10, down, 0, 0)
	if c.Next.Seen.Flown || r.E.Camp == nil {
		t.Fatal("on the ground:", c.Next.Seen)
	}
	fly(40, up, 15000, 350)
	if s := r.E.Camp(r.E.State, r.E.Tasks.Bears); !strings.Contains(s, "2 hostile fighters inbound to Batumi") {
		t.Error("mission told:", s)
	}
	alive["Hostile 1 "+tag+"-1"] = false
	fly(35, up, 15000, 350)
	if c.Next.Seen.Kills != 1 || c.Next.guess() != cpPartial {
		t.Fatalf("%+v %q", c.Next.Seen, c.Next.guess())
	}
	alive["Hostile 1 "+tag+"-2"] = false
	fly(35, up, 15000, 350)
	if c.Next.Seen.Kills != 2 || c.Next.guess() != cpOK || !strings.Contains(r.E.Tasks.CampSay, "mission accomplished") {
		t.Fatalf("%+v %q %q", c.Next.Seen, c.Next.guess(), r.E.Tasks.CampSay)
	}
	r.E.Banter.Talks = nil
	fly(20, down, 0, 5)
	if c.Next.Seen.Landed != "Batumi" || len(r.E.Banter.Talks) != 1 || !strings.Contains(r.E.Banter.Talks[0].Lines[0].Text, "2 of 2 hostile fighters destroyed") {
		t.Fatalf("%+v %v", c.Next.Seen, r.E.Banter.Talks)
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
	fly(25, geo.Vec{}, -1, 0)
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
	fly(60, geo.Vec{}, -1, 0)
	if s := k.Next.Seen; s.Lost || s.Kills != 0 {
		t.Errorf("mission quit: %+v", s)
	}
}
