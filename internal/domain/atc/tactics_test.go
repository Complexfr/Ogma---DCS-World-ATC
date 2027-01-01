package atc_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit/simkit"
)

// tac puts the player in flight, 5,000 m, heading north, in contact with the AWACS.
type tac struct {
	t   *testing.T
	e   *atc.Engine
	now time.Time
	pos geo.Vec
	hdg float64
	gs  float64
	alt float64
	foe map[string]*tacFoe
	out []string
}

type tacFoe struct {
	typ, side string
	pos       geo.Vec
	hdg, gs   float64
	alt       float64
	land      bool
}

func newTac(t *testing.T) *tac {
	r := &tac{t: t, e: atc.New(geo.Batumi), now: time.Unix(1e9, 0), pos: geo.Batumi.Center().Add(geo.Vec{X: -30 * geo.Nm, Y: 0}), hdg: 0, gs: 420, alt: 20000, foe: map[string]*tacFoe{}}
	r.e.Now = func() time.Time { return r.now }
	r.e.Pilot("own", "Colt 1-1")
	r.e.Tr.SeesOthers = true
	r.e.Out = func(p *model.Pilot, s string) {
		simkit.HeardMsg(t, p, s)
		r.out = append(r.out, s)
		t.Logf("%5.0fs %s", r.now.Sub(time.Unix(1e9, 0)).Seconds(), s)
	}
	r.run(4)
	return r
}

func (r *tac) run(sec float64) {
	for range int(sec * 2) {
		r.now = r.now.Add(500 * time.Millisecond)
		mv := func(p *geo.Vec, h, gs float64) { *p = p.Add(geo.DirVec(h).Mul(gs * geo.Kt / 2)) }
		mv(&r.pos, r.hdg, r.gs)
		put := func(p geo.Vec, f *tacFoe) traffic.Obs {
			la, lo := geo.Batumi.Geo(p)
			return traffic.Obs{Type: f.typ, Side: f.side, Lat: la, Lon: lo, AltM: f.alt * geo.Ft, AGLm: 3000, Land: f.land}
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
	r.e.HearSide(station.Awacs, s)
	if len(r.out) == n || !strings.Contains(strings.Join(r.out[n:], " "), want) {
		r.t.Errorf("%s: answer %q, want %q", s, r.out[n:], want)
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

// The pilot follows the headings to the merge, then shoots down the target.
func TestIntercept(t *testing.T) {
	r := newTac(t)
	r.foe["b"] = &tacFoe{typ: "MiG-29A", side: "red", pos: r.pos.Add(geo.Vec{X: 20 * geo.Nm, Y: 45 * geo.Nm}), hdg: 200, gs: 450, alt: 28000}
	r.foe["b2"] = &tacFoe{typ: "MiG-29A", side: "red", pos: r.pos.Add(geo.Vec{X: 20*geo.Nm + 900, Y: 45 * geo.Nm}), hdg: 200, gs: 450, alt: 28000}
	r.run(3)
	r.say("Magic, Colt 1-1, commit", "commit, target group BRAA")
	n := len(r.out)
	steer := func(sec int) {
		for range sec {
			if i := r.e.Intercept.Icpt; i != nil {
				r.hdg = geo.Norm360(r.hdg + geo.Clamp(geo.AngDiff(i.Hdg, r.hdg), -6, 6))
			}
			r.run(1)
		}
	}
	steer(60)
	r.foe["b"].hdg, r.foe["b2"].hdg = 110, 110
	steer(20)
	if !r.heard(n, "maneuver, beam") {
		t.Error("maneuver not called")
	}
	r.foe["b"].hdg, r.foe["b2"].hdg = 200, 200
	steer(240)
	if !r.heard(n, "merged") {
		t.Error("never reached the merge")
	}
	r.foe = map[string]*tacFoe{"c": {typ: "Su-27", side: "red", pos: r.pos.Add(geo.Vec{X: 0, Y: 60 * geo.Nm}), hdg: 90, gs: 400, alt: 25000}}
	n = len(r.out)
	steer(45)
	if !r.heard(n, "vanished, next group BRAA") {
		t.Error("next group not offered")
	}
	r.say("Colt 1-1, commit", "Su-27")
	r.say("Colt 1-1, judy", "your intercept")
	r.say("Colt 1-1, skip it", "skip it")
	r.foe = map[string]*tacFoe{}
	r.run(20)
	r.say("Colt 1-1, commit", "picture clean")
}

// A target lost just before Ogma follows another airfield was last seen at the same place.
func TestInterceptLostOtherField(t *testing.T) {
	lost := func(other bool) string {
		r := newTac(t)
		r.foe["b"] = &tacFoe{typ: "Su-27", side: "red", pos: r.pos.Add(geo.Vec{X: 20 * geo.Nm, Y: 60 * geo.Nm}), hdg: 0, gs: 420, alt: 25000}
		r.run(5)
		r.say("Magic, Colt 1-1, commit", "commit, target group")
		delete(r.foe, "b")
		for range 60 {
			if r.e.Tr.Others["b"] == nil {
				break
			}
			r.run(1)
		}
		if other {
			f := geo.FieldNamed("Caucase", "Kutaisi")
			if r.e.SetField(f); f == nil || r.e.F != f {
				t.Fatal("airfield not changed")
			}
		}
		n := len(r.out)
		r.run(30)
		for _, s := range r.out[n:] {
			if _, at, ok := strings.Cut(s, "target group faded, last position "); ok {
				return at
			}
		}
		t.Fatal("loss of the target not announced: ", r.out[n:])
		return ""
	}
	if a, b := lost(false), lost(true); a != b {
		t.Errorf("last position %q, %q after the change of airfield", a, b)
	}
}

func TestInterceptBogey(t *testing.T) {
	r := newTac(t)
	r.foe["b"] = &tacFoe{typ: "Yak-40", side: "", pos: r.pos.Add(geo.Vec{X: 0, Y: 14 * geo.Nm}), hdg: 90, gs: 300, alt: 22000}
	r.run(3)
	r.say("Magic, Colt 1-1, request intercept", "identify, do not fire")
}

func TestSams(t *testing.T) {
	r := newTac(t)
	r.foe["s"] = &tacFoe{typ: "Kub 2P25 ln", side: "red", pos: r.pos.Add(geo.Vec{X: 0, Y: 32 * geo.Nm}), land: true}
	r.foe["s2"] = &tacFoe{typ: "Kub 2P25 ln", side: "red", pos: r.pos.Add(geo.Vec{X: 200, Y: 32 * geo.Nm}), land: true}
	r.foe["z"] = &tacFoe{typ: "ZU-23 Emplacement", side: "red", pos: r.pos.Add(geo.Vec{X: 0, Y: 10 * geo.Nm}), land: true}
	r.run(3)
	r.say("Magic, Colt 1-1, any surface threats", "1 known site, S A 6 bears")
	r.e.SidePilot(station.Awacs).Told = map[string]time.Time{}
	n := len(r.out)
	r.run(200)
	if !r.heard(n, "caution, S A 6") || !r.heard(n, "to avoid") || !r.heard(n, "inside S A 6 threat range") {
		t.Error(r.out[n:])
	}
	r = newTac(t)
	r.foe["s"] = &tacFoe{typ: "SA-11 Buk LN 9A310M1", side: "red", pos: r.pos.Add(geo.Vec{X: 0, Y: 60 * geo.Nm}), land: true}
	r.run(3)
	from, to := r.pos, r.pos.Add(geo.Vec{X: 0, Y: 130 * geo.Nm})
	route, ok := r.e.Raids.Saferoute(from, to, r.e.Raids.Sams())
	if !ok || len(route) < 3 || len(route) > 6 {
		t.Error(ok, route)
	}
	long := 0.0
	for i := 1; i < len(route); i++ {
		long += route[i].Sub(route[i-1]).Len()
	}
	if long > 1.35*to.Sub(from).Len() {
		t.Error("detour too long", long/geo.Nm)
	}
	r.say("Colt 1-1, request safe route to Sukhumi", "route to Sukhumi")
	if r.e.Intercept.Icpt != nil || len(r.e.Raids.Route) < 2 {
		t.Error("route not kept")
	}
}

func TestRaid(t *testing.T) {
	r := newTac(t)
	r.say("Magic, Colt 1-1, say time on target", "no raid planned")
	r.foe["t"] = &tacFoe{typ: "T-72B", side: "red", pos: r.pos.Add(geo.Vec{X: 0, Y: 35 * geo.Nm}), land: true}
	r.run(2)
	r.say("Magic, Colt 1-1, request raid, time on target 9 minutes", "raid as strike, target bears")
	// A second player, on suppression, shares the raid.
	b := atc.New(geo.Batumi)
	b.Now, b.Air = r.e.Now, r.e.Air
	b.Pilot("own", "Viper 2-1")
	b.Tr.SeesOthers = true
	b.Tr.SetOwn(traffic.Obs{ID: "v", Type: "F-16C_50", Side: "blue", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon - 1, AltM: 6000, AGLm: 5000}, r.now)
	var said string
	b.Out = func(p *model.Pilot, s string) { simkit.HeardMsg(t, p, s); said = s }
	b.HearSide(station.Awacs, "Magic, Viper 2-1, join the raid as SEAD")
	if !strings.Contains(said, "raid as suppression") || !strings.Contains(said, "2 flights in the package") || !strings.Contains(said, "block 16 to 17") {
		t.Error(said)
	}
	if d := r.e.Raids.Slot().Tot.Sub(b.Raids.Slot().Tot); d != 2*time.Minute {
		t.Error("slots:", d)
	}
	// Hold in place, then leave on command.
	n := len(r.out)
	for range 400 {
		if r.heard(n, "push, push, push") {
			break
		}
		r.hdg = math.Mod(r.hdg+6, 360)
		r.run(1)
	}
	if !r.heard(n, "push, push, push") {
		t.Fatal("never pushed", r.out[n:])
	}
	for range 500 {
		r.hdg = r.foe["t"].pos.Sub(r.pos).Hdg()
		if _, k, l := r.e.Raids.RaidSpeed(r.e.Air.Raid, r.e.Raids.Slot()); l > 30 {
			r.gs = geo.Clamp(k, 250, 550)
		}
		r.run(1)
		if r.heard(n, "on target") {
			break
		}
	}
	if !r.heard(n, "on target") {
		t.Error("arrival not announced", r.out[n:])
	}
	said = ""
	r.e.HearSide(station.Awacs, "Magic, abort the raid")
	if !strings.Contains(said, "raid cancelled") || r.e.Air.Raid == nil || !r.e.Air.Raid.Over {
		t.Error(said)
	}
}
