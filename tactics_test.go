package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

// tac place le joueur en vol, 5 000 m, cap au nord, au contact de l'AWACS.
type tac struct {
	t   *testing.T
	e   *Engine
	now time.Time
	pos Vec
	hdg float64
	gs  float64
	alt float64
	foe map[string]*tacFoe
	out []string
}

type tacFoe struct {
	typ, side string
	pos       Vec
	hdg, gs   float64
	alt       float64
	land      bool
}

func newTac(t *testing.T) *tac {
	r := &tac{t: t, e: newEngine(batumi), now: time.Unix(1e9, 0), pos: batumi.Center().Add(Vec{-30 * nm, 0}), hdg: 0, gs: 420, alt: 20000, foe: map[string]*tacFoe{}}
	r.e.Now = func() time.Time { return r.now }
	r.e.Pilot("own", "Colt 1-1")
	r.e.Tr.SeesOthers = true
	r.e.Out = func(p *Pilot, s string) {
		heardMsg(p, s)
		r.out = append(r.out, s)
		t.Logf("%5.0fs %s", r.now.Sub(time.Unix(1e9, 0)).Seconds(), s)
	}
	r.run(4)
	return r
}

func (r *tac) run(sec float64) {
	for range int(sec * 2) {
		r.now = r.now.Add(500 * time.Millisecond)
		mv := func(p *Vec, h, gs float64) { *p = p.Add(dirVec(h).Mul(gs * kt / 2)) }
		mv(&r.pos, r.hdg, r.gs)
		put := func(p Vec, f *tacFoe) Obs {
			la, lo := batumi.Geo(p)
			return Obs{Type: f.typ, Side: f.side, Lat: la, Lon: lo, AltM: f.alt * ft, AGLm: 3000, Land: f.land}
		}
		o := put(r.pos, &tacFoe{typ: "FA-18C_hornet", side: "blue", alt: r.alt})
		o.ID = "me"
		r.e.Tr.SetOwn(o, r.now)
		for id, f := range r.foe {
			mv(&f.pos, f.hdg, f.gs)
			o := put(f.pos, f)
			o.ID = id
			if f.land {
				r.e.Tr.PutShip(o, r.now)
			} else {
				r.e.Tr.Put(o, r.now)
			}
		}
		if r.now.UnixMilli()%1000 == 0 {
			r.e.Tick()
		}
	}
}

func (r *tac) say(s, want string) {
	r.t.Helper()
	r.t.Log("PILOTE", s)
	n := len(r.out)
	r.e.HearSide(svcAwacs, s)
	if len(r.out) == n || !strings.Contains(strings.Join(r.out[n:], " "), want) {
		r.t.Errorf("%s : réponse %q, attendu %q", s, r.out[n:], want)
	}
}

func (r *tac) heard(from int, s string) bool {
	for _, x := range r.out[min(from, len(r.out)):] {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

// Le pilote suit les caps jusqu'à la fusion, puis abat la cible.
func TestIntercept(t *testing.T) {
	r := newTac(t)
	r.foe["b"] = &tacFoe{typ: "MiG-29A", side: "red", pos: r.pos.Add(Vec{20 * nm, 45 * nm}), hdg: 200, gs: 450, alt: 28000}
	r.foe["b2"] = &tacFoe{typ: "MiG-29A", side: "red", pos: r.pos.Add(Vec{20*nm + 900, 45 * nm}), hdg: 200, gs: 450, alt: 28000}
	r.run(3)
	r.say("Magic, Colt 1-1, commit", "commit, target group BRAA")
	n := len(r.out)
	steer := func(sec int) {
		for range sec {
			if i := r.e.icpt; i != nil {
				r.hdg = norm360(r.hdg + clamp(angDiff(i.hdg, r.hdg), -6, 6))
			}
			r.run(1)
		}
	}
	steer(60)
	r.foe["b"].hdg, r.foe["b2"].hdg = 110, 110
	steer(20)
	if !r.heard(n, "maneuver, beam") {
		t.Error("manœuvre non annoncée")
	}
	r.foe["b"].hdg, r.foe["b2"].hdg = 200, 200
	steer(240)
	if !r.heard(n, "merged") {
		t.Error("jamais arrivé à la fusion")
	}
	r.foe = map[string]*tacFoe{"c": {typ: "Su-27", side: "red", pos: r.pos.Add(Vec{0, 60 * nm}), hdg: 90, gs: 400, alt: 25000}}
	n = len(r.out)
	steer(45)
	if !r.heard(n, "vanished, next group BRAA") {
		t.Error("groupe suivant non proposé")
	}
	r.say("Colt 1-1, commit", "Su-27")
	r.say("Colt 1-1, judy", "your intercept")
	r.say("Colt 1-1, skip it", "skip it")
	r.foe = map[string]*tacFoe{}
	r.run(20)
	r.say("Colt 1-1, commit", "picture clean")
}

func TestInterceptBogey(t *testing.T) {
	r := newTac(t)
	r.foe["b"] = &tacFoe{typ: "Yak-40", side: "", pos: r.pos.Add(Vec{0, 14 * nm}), hdg: 90, gs: 300, alt: 22000}
	r.run(3)
	r.say("Magic, Colt 1-1, request intercept", "identify, do not fire")
}

func TestSams(t *testing.T) {
	r := newTac(t)
	r.foe["s"] = &tacFoe{typ: "Kub 2P25 ln", side: "red", pos: r.pos.Add(Vec{0, 32 * nm}), land: true}
	r.foe["s2"] = &tacFoe{typ: "Kub 2P25 ln", side: "red", pos: r.pos.Add(Vec{200, 32 * nm}), land: true}
	r.foe["z"] = &tacFoe{typ: "ZU-23 Emplacement", side: "red", pos: r.pos.Add(Vec{0, 10 * nm}), land: true}
	r.run(3)
	r.say("Magic, Colt 1-1, any surface threats", "1 known site, S A 6 bears")
	r.e.sidePilot(svcAwacs).told = map[string]time.Time{}
	n := len(r.out)
	r.run(200)
	if !r.heard(n, "caution, S A 6") || !r.heard(n, "to avoid") || !r.heard(n, "inside S A 6 threat range") {
		t.Error(r.out[n:])
	}
	r = newTac(t)
	r.foe["s"] = &tacFoe{typ: "SA-11 Buk LN 9A310M1", side: "red", pos: r.pos.Add(Vec{0, 60 * nm}), land: true}
	r.run(3)
	from, to := r.pos, r.pos.Add(Vec{0, 130 * nm})
	route, ok := r.e.saferoute(from, to, r.e.sams())
	if !ok || len(route) < 3 || len(route) > 6 {
		t.Error(ok, route)
	}
	long := 0.0
	for i := 1; i < len(route); i++ {
		long += route[i].Sub(route[i-1]).Len()
	}
	if long > 1.35*to.Sub(from).Len() {
		t.Error("détour trop long", long/nm)
	}
	r.say("Colt 1-1, request safe route to Sukhumi", "route to Sukhumi")
	if r.e.icpt != nil || len(r.e.Route) < 2 {
		t.Error("route non gardée")
	}
}

func TestRaid(t *testing.T) {
	r := newTac(t)
	r.say("Magic, Colt 1-1, say time on target", "no raid planned")
	r.foe["t"] = &tacFoe{typ: "T-72B", side: "red", pos: r.pos.Add(Vec{0, 35 * nm}), land: true}
	r.run(2)
	r.say("Magic, Colt 1-1, request raid, time on target 9 minutes", "raid as strike, target bears")
	// Un deuxième joueur, en suppression, partage le raid.
	b := newEngine(batumi)
	b.Now, b.Air = r.e.Now, r.e.Air
	b.Pilot("own", "Viper 2-1")
	b.Tr.SeesOthers = true
	b.Tr.SetOwn(Obs{ID: "v", Type: "F-16C_50", Side: "blue", Lat: batumi.Lat, Lon: batumi.Lon - 1, AltM: 6000, AGLm: 5000}, r.now)
	var said string
	b.Out = func(p *Pilot, s string) { heardMsg(p, s); said = s }
	b.HearSide(svcAwacs, "Magic, Viper 2-1, join the raid as SEAD")
	if !strings.Contains(said, "raid as suppression") || !strings.Contains(said, "2 flights in the package") || !strings.Contains(said, "block 16 to 17") {
		t.Error(said)
	}
	if d := r.e.slot().tot.Sub(b.slot().tot); d != 2*time.Minute {
		t.Error("créneaux :", d)
	}
	// Attente sur place, puis départ à l'ordre.
	n := len(r.out)
	for range 400 {
		if r.heard(n, "push, push, push") {
			break
		}
		r.hdg = math.Mod(r.hdg+6, 360)
		r.run(1)
	}
	if !r.heard(n, "push, push, push") {
		t.Fatal("jamais parti", r.out[n:])
	}
	for range 500 {
		r.hdg = r.foe["t"].pos.Sub(r.pos).Hdg()
		if _, k, l := r.e.raidSpeed(r.e.Air.raid, r.e.slot()); l > 30 {
			r.gs = clamp(k, 250, 550)
		}
		r.run(1)
		if r.heard(n, "on target") {
			break
		}
	}
	if !r.heard(n, "on target") {
		t.Error("arrivée non annoncée", r.out[n:])
	}
	said = ""
	r.e.HearSide(svcAwacs, "Magic, abort the raid")
	if !strings.Contains(said, "raid cancelled") || r.e.Air.raid == nil || !r.e.Air.raid.over {
		t.Error(said)
	}
}
