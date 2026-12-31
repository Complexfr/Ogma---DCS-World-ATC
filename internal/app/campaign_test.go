package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/mission"
	"ogma/internal/app/core"
	"ogma/internal/app/play"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
	"ogma/internal/testkit/simkit"
)

func campNew(t *testing.T, q play.CampAsk) *play.Campaign {
	c, err := play.NewCampaign(filepath.Join(t.TempDir(), "campaign.json"), q)
	if err != nil {
		t.Fatal(q, err)
	}
	return c
}

// Every campaign runs to its end, every mission gets written, and the result counts.
func TestCampaignPlays(t *testing.T) {
	same := func(s string) string { return s }
	for _, q := range []play.CampAsk{{Map: "Caucase", Base: "Batumi", Plane: "FA-18C_hornet", Side: "blue", Seats: 1, Level: 1, Len: 6}, {Map: "Syrie", Base: "Incirlik", Plane: "F-16C_50", Side: "blue", Seats: 3, Level: 2, Len: 8}, {Map: "Normandie", Base: "", Plane: "P-51D", Side: "blue", Seats: 1, Level: 0, Len: 4}, {Map: "Nevada", Base: "Nellis", Plane: "F-15ESE", Side: "red", Seats: 1, Level: 1, Len: 6}, {Map: "Caucase", Base: "Kobuleti", Plane: "Ka-50_3", Side: "red", Seats: 2, Level: 0, Len: 4}, {Map: "Golfe Persique", Base: "", Plane: "FA-18C_hornet", Side: "blue", Seats: 1, Level: 2, Len: 10}} {
		if mission.MizAll().Maps[q.Map] == nil {
			t.Fatal("map", q.Map)
		}
		if q.Base == "" {
			q.Base = play.CampFields(q.Map, q.Plane)[0].Name
		}
		for _, how := range []string{play.CpOK, play.CpFail, play.CpPartial, ""} {
			c := campNew(t, q)
			kinds := map[string]int{}
			for i := 0; c.On(); i++ {
				if i > q.Len {
					t.Fatal("never ends")
				}
				a := c.Target()
				b, brief, _, err := mission.Make(a, same)
				if err != nil {
					t.Fatalf("%v %s : %v", q, c.Next.Kind, err)
				}
				m := testkit.MizPart(t, b, "mission")
				kinds[c.Next.Kind]++
				if n := strings.Count(m, "Hostile "); (n > 0) != (c.Next.Foes > 0) || !strings.Contains(m, c.Tag()) || c.Next.Kind == play.CpStrike && (strings.Count(m, `"Target 6 `+c.Tag()) != 2 || strings.Contains(m, `"Range"`)) || brief == "" {
					t.Fatalf("mission %+v", c.Next)
				}
				r := how
				if r == "" {
					r = []string{play.CpOK, play.CpFail, play.CpPartial}[c.Dice("essai", 3)]
				}
				c.Next.Made = true
				if err := c.Settle(r); err != nil {
					t.Fatal(err)
				}
			}
			t.Log(q.Map, how, c.End, c.Front, len(c.Past), kinds)
			if how == play.CpOK && c.End != "gagnee" || how == play.CpFail && c.End != "perdue" {
				t.Error(q, how, c.End)
			}
			if l := play.LoadCampaign(filepath.Dir(c.Path)); l.End != c.End || len(l.Past) != len(c.Past) {
				t.Error("not saved")
			}
		}
	}
}

func TestCampaignConsequences(t *testing.T) {
	c := campNew(t, play.CampAsk{Map: "Caucase", Base: "Kutaisi", Plane: "F-16C_50", Side: "blue", Seats: 1, Level: 1, Len: 8})
	c.Next.Kind, c.Next.Made = play.CpDefend, true
	c.Settle(play.CpFail)
	if c.Next.Kind != play.CpFerry && c.Next.From == "Kutaisi" {
		t.Error("airfield hit, departure unchanged")
	}
	c = campNew(t, play.CampAsk{Map: "Caucase", Base: "Kutaisi", Plane: "F-16C_50", Side: "blue", Seats: 1, Level: 1, Len: 8})
	c.Next.Kind = play.CpStrike
	n := *c
	n.Past = nil
	c.Settle(play.CpOK)
	n.Settle(play.CpFail)
	if c.Next.Kind != play.CpFerry && c.Next.Kind == n.Next.Kind && c.Next.Foes >= n.Next.Foes && n.Next.Foes > 1 {
		t.Error("the strike changes nothing:", c.Next.Foes, n.Next.Foes)
	}
	jets := c.Jets
	c.Next.Seen = play.CampSeen{Flown: true, Lost: true}
	if c.Settle(play.CpFail); c.Jets != jets-1 {
		t.Error("lost aircraft not counted")
	}
}

// A whole flight: takeoff, fighters destroyed, return, announcements.
func TestCampaignFlight(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	q := play.CampAsk{Map: "Caucase", Base: "Batumi", Plane: "F-16C_50", Side: "blue", Seats: 1, Level: 1, Len: 6}
	a := emptyApp()
	a.E = r.E
	a.Cfg = core.Defaults()
	a.Campaigns.Current = campNew(t, q)
	a.Cfg.Source = "dcs"
	c := a.Campaigns.Current
	c.Next.Kind, c.Next.Foes, c.Next.Dist, c.Next.Made = play.CpDefend, 2, 40, true
	c.Next.From, c.Next.To = "Batumi", "Batumi"
	tag := c.Tag()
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
			a.Campaigns.CampTick(r.Now)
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
	if c.Next.Seen.Kills != 1 || c.Next.Guess() != play.CpPartial {
		t.Fatalf("%+v %q", c.Next.Seen, c.Next.Guess())
	}
	alive["Hostile 1 "+tag+"-2"] = false
	fly(35, up, 15000, 350)
	if c.Next.Seen.Kills != 2 || c.Next.Guess() != play.CpOK || !strings.Contains(r.E.Tasks.CampSay, "mission accomplished") {
		t.Fatalf("%+v %q %q", c.Next.Seen, c.Next.Guess(), r.E.Tasks.CampSay)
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
	if fly(3, down, 0, 0); c.Next.Seen != (play.CampSeen{}) {
		t.Errorf("restart: %+v", c.Next.Seen)
	}
	// Aircraft lost in flight, the world goes on.
	fly(40, up, 15000, 350)
	fly(25, geo.Vec{}, -1, 0)
	if !c.Next.Seen.Lost || c.Next.Guess() != play.CpFail {
		t.Errorf("loss: %+v", c.Next.Seen)
	}
	// Mission quit abruptly: nothing is counted.
	k := campNew(t, q)
	a.Campaigns.Current, k.Next = k, c.Next
	k.Next.Seen, k.ID = play.CampSeen{}, c.ID
	fly(40, up, 15000, 350)
	for n := range alive {
		alive[n] = false
	}
	fly(60, geo.Vec{}, -1, 0)
	if s := k.Next.Seen; s.Lost || s.Kills != 0 {
		t.Errorf("mission quit: %+v", s)
	}
}
