package main

import (
	"math"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The overlay script and the mission script, together in a fake mission.
func TestMissionLua(t *testing.T) {
	if exec.Command("lua5.1", "-v").Run() != nil {
		t.Skip("lua5.1 missing")
	}
	b, err := exec.Command("lua5.1", "testdata/dcs/mission.lua", "assets").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(b))
	}
	for _, w := range []string{
		"attente: push G2 Orbit 900; ok; ok; pop G2; ok; ok\n",
		"refus: ok; ok; ok; ok\n", // player, aircraft on the ground, unknown name, code slipped into a name
		"levee: push G2 Orbit 900; ok; pop G2\n",
		"escorte: spawn F-15C; ok; roe Ogma Escort 0; task Ogma Escort Escort 11\n",
		"Mission 22", "missile: ok; detruit un\n", "coupe: ok\n", "etat: ferme; client; ok\n",
	} {
		if !strings.Contains(string(b), w) {
			t.Errorf("%q missing from\n%s", w, b)
		}
	}
}

func iaRig(t *testing.T) (*crewRig, *[]string) {
	c := newCrewRig(t, "far")
	var sent []string
	old := toOverlay
	toOverlay = func(s string) {
		if strings.HasPrefix(s, "X\t") {
			sent = append(sent, strings.ReplaceAll(strings.TrimPrefix(s, "X\t"), "\t", " "))
		}
	}
	t.Cleanup(func() { toOverlay = old })
	c.a.cfg.Source, c.a.cfg.AIOrders = "dcs", true
	c.a.ia.state, c.a.ia.at = "ok", time.Now()
	c.a.e.Tr.OwnPilot = "Bob"
	return c, &sent
}

func TestEscort(t *testing.T) {
	c, sent := iaRig(t)
	for _, x := range [][3]string{
		{"I need an escort", "escort 0 Bob", "joining on your right"},
		{"Escort, attack", "order attack Bob", "Engaging"},
		{"Escort, weapons hold", "order quiet Bob", "Holding fire"},
		{"Escort, orbit here", "order orbit Bob", "Holding here"},
		{"Escort, cover me", "order cover Bob", "we cover you"},
		{"Escorte, attaquez", "order attack Bob", "Engaging"},
		{"Escort, go home", "order home Bob", "heading home"},
	} {
		*sent = nil
		got := c.say(x[0])
		c.want(got, x[2])
		if strings.Join(*sent, ",") != x[1] {
			t.Errorf("%q : %q", x[0], *sent)
		}
	}
	c.a.cfg.AIOrders = false
	*sent = nil
	c.want(c.say("Escort, attack"), "Escorte impossible")
	if len(*sent) > 0 {
		t.Error("order sent with the option off", *sent)
	}
}

func TestAITraffic(t *testing.T) {
	r := newRig(t, "hold")
	var sent []string
	r.e.Order = func(v string, a ...string) { sent = append(sent, v+" "+strings.Join(a, " ")) }
	r.p.Rwy, r.p.Phase, r.p.Svc = "31", phHold, svcTower
	d := 5 * nm
	at := func() {
		p := batumi.From("31", d, 0)
		r.put("ia", "F-15C", "", p, 1800, 180, batumi.RwyHdg("31"))
		r.e.Tr.Others["ia"].Pilot = "ia"
	}
	for i := 0; i < 12; i++ {
		at()
		r.run(1)
	}
	if strings.Join(sent, ",") != "hold ia" {
		t.Fatal("hold:", sent)
	}
	if l := r.e.chatter(true, nil); len(l) != 1 || l[0].Svc != svcTower || len(l[0].Lines) != 2 || !strings.Contains(l[0].Lines[0].Text, "orbit present position") {
		t.Error(l)
	}
	r.p.Phase = phDep
	at()
	r.run(2)
	if strings.Join(sent, ",") != "hold ia,go ia" {
		t.Error("release:", sent)
	}
}

func TestMissileTrainer(t *testing.T) {
	c, _ := iaRig(t)
	c.a.cfg.Trainer = true
	fly := func(miss float64) string {
		c.n = len(c.a.log)
		now := time.Now()
		o := c.a.e.Tr.Own
		dir := dirVec(o.Trk + 90)
		for d := 15000.0; d > -3000; d -= 90 {
			now = now.Add(100 * time.Millisecond)
			o.Seen = now
			if miss == 0 && d < 150 {
				c.a.missiles(exportMsg{}, now.Add(300*time.Millisecond))
				break
			}
			lat, lon := c.a.e.F.Geo(o.Pos.Add(dir.Mul(d)).Add(dirVec(o.Trk).Mul(miss * math.Min(1, (15000-d)/15000))))
			c.a.missiles(exportMsg{L: [][]any{{"9", "R-27", lat, lon, o.AltFt * ft, 0.0, 4.0}, {"8", "bombe", lat, lon, 0.0, 0.0, 5.0}}}, now)
		}
		return c.heard()
	}
	got := fly(0)
	c.want(got, "Missile, 3 o'clock, 8 miles")
	c.want(got, "Break now")
	c.want(got, "You would have been hit")
	got = fly(700)
	c.want(got, "Missile defeated, closest")
	if strings.Contains(got, "would have been") {
		t.Error(got)
	}
	c.a.cfg.Trainer = false
	if got = fly(0); got != "" {
		t.Error("trainer off:", got)
	}
}
