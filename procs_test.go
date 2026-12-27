package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestHungOrdnance(t *testing.T) {
	r := newRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, hung ordnance, request straight in approach")
	r.want("avoid overflight of populated areas")
	r.hear("Colt 1-1, hung bomb on station 4")
	r.want("straight-in approach")
	r = newRig(t, "parking")
	r.p.Phase, r.p.contacted, r.p.hung = phRollout, true, "live"
	r.hear("Batumi Ground, Colt 1-1, runway vacated")
	r.want("isolated parking")
	r.hear("Colt 1-1, dearm complete")
	r.want("taxi to parking")
}

func TestCable(t *testing.T) {
	r := newRig(t, "inbound")
	r.s.Own.typ = "FA-18C_hornet"
	r.run(1)
	r.hear("Batumi Tower, Colt 1-1, brake failure, request approach end cable")
	r.want("approach end cable indicates up")
	r.hear("Colt 1-1, hook down")
	r.want("cable indicates up")
	r.s.Own.typ = "A-10C_2"
	r.run(1)
	r.p.cable = false
	r.hear("Colt 1-1, request arrested landing")
	r.want("no hook")
	r = newRig(t, "parking")
	r.s.Own.pos = batumi.From("13", -1000, 0)
	r.run(1)
	r.p.Phase, r.p.contacted = phRollout, true
	r.hear("Batumi Tower, Colt 1-1, cable, cable, cable")
	r.want("departure end cable")
	r.hear("Colt 1-1, in the cable")
	r.want("runway closed")
	r.hear("Colt 1-1, clear of the cable")
	r.want("vacate the runway")
}

func TestReports(t *testing.T) {
	r := newRig(t, "inbound")
	for _, x := range [][3]string{
		{"Batumi Tower, Colt 1-1, moderate turbulence at 5000 feet", "moderate turbulence at 5000 feet", "Pilot report, moderate turbulence at 5000"},
		{"Colt 1-1, flock of birds near the runway", "bird condition moderate", "Bird condition moderate"},
		{"Colt 1-1, braking action poor", "braking action poor", "braking action poor"},
		{"Colt 1-1, light icing at flight level 180", "light icing at flight level 180", "light icing"},
		{"Colt 1-1, cloud tops at 12000", "cloud tops 12000 feet", "cloud tops 12"},
		{"Colt 1-1, wind shear on final", "wind shear on final", "wind shear"},
	} {
		r.hear(x[0])
		r.want(x[1])
		if s := r.e.atisText(); !strings.Contains(s, x[2]) {
			t.Errorf("ATIS : %q sans %q", s, x[2])
		}
	}
	r.hear("Colt 1-1, any pilot reports")
	r.want("braking action poor")
	r.now = r.now.Add(time.Hour)
	if s := r.e.Air.atisText(r.e); s != "" {
		t.Error("compte rendu périmé gardé :", s)
	}
}

func TestNordo(t *testing.T) {
	r := newRig(t, "parking")
	var l []string
	r.e.Light = func(c, m string) { l = append(l, c+"/"+m) }
	r.hear("Batumi Ground, Colt 1-1, request no radio departure")
	r.want("light signals")
	r.run(3)
	r.s.Own.pos = r.e.holdPos(r.p, r.p.Rwy)
	r.run(3)
	n := len(r.out)
	at := func(x, y, alt, spd, hdg float64) {
		r.s.Own.pos, r.s.Own.alt, r.s.Own.spd, r.s.Own.hdg = batumi.From(r.p.Rwy, x, y), alt, spd, hdg
		r.run(4)
	}
	h := batumi.RwyHdg(r.p.Rwy)
	at(-1500, 0, 1000, 250, h)
	at(-9*nm, 0, 3000, 300, h)
	at(0, 2.5*nm, 1500, 250, norm360(h+180))
	at(3*nm, 0, 1000, 150, h)
	t.Log(l)
	s := strings.Join(l, " ")
	last := 0
	for _, x := range []string{"éclats verts/autorisé à rouler", "vert fixe/autorisé à décoller", "éclats verts/reviens", "vert fixe/autorisé à atterrir"} {
		i := strings.Index(s, x)
		if i < last {
			t.Errorf("signal %q absent ou dans le désordre", x)
		}
		last = max(i, 0)
	}
	if len(r.out) != n {
		t.Error("la tour a parlé :", r.out[n:])
	}
	// Battement d'ailes en arrivant sans avoir parlé.
	r = newRig(t, "inbound")
	r.s.Own.pos, r.s.Own.alt = batumi.From("13", 3*nm, 0), 1500
	r.run(1)
	for i := range 12 {
		r.e.SetBank(35 * math.Cos(float64(i)*math.Pi/2+0.1))
		r.now = r.now.Add(500 * time.Millisecond)
	}
	if !r.p.Nordo {
		t.Error("battement d'ailes non vu")
	}
}

func TestRangeScore(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source, a.plane = "dcs", "FA-18C_hornet"
	a.setPlayer("Bob")
	var out []string
	a.e.Out = func(p *Pilot, s string) { heardMsg(p, s); out = append(out, s) }
	f := a.e.F
	c := Vec{20000, 5000}
	lat, lon := f.Geo(c)
	a.e.NoFly = []NoFly{{Map: f.Map, Name: "Alpha", Lat: lat, Lon: lon, Radius: 5, Range: true}}
	a.e.sidePilot(svcRange).ranged = true
	now := time.Now()
	drop := func(miss Vec, n int) string {
		out = nil
		k := now
		for i := range 100 {
			dt := float64(i) * 0.1
			now = k.Add(time.Duration(dt*1000) * time.Millisecond)
			own := c.Add(miss).Add(Vec{0, -2000 + 200*dt})
			la, lo := f.Geo(own)
			a.e.Tr.SetOwn(Obs{ID: "1", Type: "FA-18C_hornet", Lat: la, Lon: lo, AltM: 600, AGLm: 500}, now)
			alt := 599 - 4.905*dt*dt
			m := exportMsg{K: "b"}
			for j := range n {
				if alt > 100 {
					bl, bo := f.Geo(own.Add(Vec{float64(j) * 20, 0}))
					m.L = append(m.L, []any{itoa(uint32(j + 5)), "weapons.bombs.Mk_82", bl, bo, alt, 100.0})
				}
			}
			a.shots(m, now)
			a.scoreTick(now)
		}
		for range 10 {
			now = now.Add(time.Second)
			a.scoreTick(now)
		}
		return strings.Join(out, " ")
	}
	// Chute de 499 m : 10,09 s ; la simulation s'arrête avant, d'où 9,9 s.
	s := drop(Vec{30, 0}, 1)
	t.Log(s, a.book.l)
	if len(a.book.l) != 0 {
		t.Error("bombe encore en l'air notée")
	}
	a.shots(exportMsg{K: "b"}, now)
	a.scoreTick(now.Add(3 * time.Second))
	t.Log(out, a.book.l)
	a.book.add(Score{Who: "Al", M: 3, N: 1})
	a.book.add(Score{Who: "Bob", M: 40, N: 1})
	if r := a.book.ranks(); r[0].Who != "Al" || len(r) != 2 {
		t.Errorf("classement %+v", r)
	}
	out = nil
	a.e.HearSide(svcRange, "Range Control, Colt 1-1, say my score")
	if len(out) == 0 || !strings.Contains(out[0], "rank 2 of 2") {
		t.Error(out)
	}
	if b := loadBook(a.dir); len(b.l) != len(a.book.l) {
		t.Error("scores non gardés")
	}
}
