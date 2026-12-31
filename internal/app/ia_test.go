package app

import (
	"math"
	"os/exec"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/geo"
	"ogma/internal/testkit"
)

// The overlay script and the mission script, together in a fake mission.
func TestMissionLua(t *testing.T) {
	if exec.Command("lua5.1", "-v").Run() != nil {
		t.Skip("lua5.1 missing")
	}
	b, err := exec.Command("lua5.1", testkit.Path("testdata/dcs/mission.lua"), testkit.Path("assets")).CombinedOutput()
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
	old := dcs.ToOverlay
	dcs.ToOverlay = func(s string) {
		if strings.HasPrefix(s, "X\t") {
			sent = append(sent, strings.ReplaceAll(strings.TrimPrefix(s, "X\t"), "\t", " "))
		}
	}
	t.Cleanup(func() { dcs.ToOverlay = old })
	c.a.Cfg.Source, c.a.Cfg.AIOrders = "dcs", true
	c.a.Wingmates.Ia.State, c.a.Wingmates.Ia.At = "ok", time.Now()
	c.a.E.Tr.OwnPilot = "Bob"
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
	c.a.Cfg.AIOrders = false
	*sent = nil
	c.want(c.say("Escort, attack"), "Escorte impossible")
	if len(*sent) > 0 {
		t.Error("order sent with the option off", *sent)
	}
}

func TestMissileTrainer(t *testing.T) {
	c, _ := iaRig(t)
	c.a.Cfg.Trainer = true
	fly := func(miss float64) string {
		c.n = len(c.a.Log)
		now := time.Now()
		o := c.a.E.Tr.Own
		dir := geo.DirVec(o.Trk + 90)
		for d := 15000.0; d > -3000; d -= 90 {
			now = now.Add(100 * time.Millisecond)
			o.Seen = now
			if miss == 0 && d < 150 {
				c.a.Wingmates.Missiles(dcs.ExportMsg{}, now.Add(300*time.Millisecond))
				break
			}
			lat, lon := c.a.E.F.Geo(o.Pos.Add(dir.Mul(d)).Add(geo.DirVec(o.Trk).Mul(miss * math.Min(1, (15000-d)/15000))))
			c.a.Wingmates.Missiles(dcs.ExportMsg{L: [][]any{{"9", "R-27", lat, lon, o.AltFt * geo.Ft, 0.0, 4.0}, {"8", "bombe", lat, lon, 0.0, 0.0, 5.0}}}, now)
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
	c.a.Cfg.Trainer = false
	if got = fly(0); got != "" {
		t.Error("trainer off:", got)
	}
}
