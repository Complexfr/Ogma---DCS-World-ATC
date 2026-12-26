package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestClosedArrival(t *testing.T) {
	r := newRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.run(8)
	said := r.said("runway 13 closed for repairs, expect 45 minutes, alternate Kobuleti")
	r.e.toggleRwy()
	r.until(10, "annonce de fermeture", said)
	r.hear("Colt 1-1, request landing")
	r.want("closed for repairs")
	n := len(r.out)
	r.run(120)
	for _, s := range r.out[n:] {
		if strings.Contains(s, "cleared to land") {
			t.Error("atterrissage autorisé sur une piste fermée :", s)
		}
	}
	if !strings.Contains(r.e.atisText(), "Runway 13 31 closed") {
		t.Error(r.e.atisText())
	}
	open := r.said("runway 13 open")
	r.e.toggleRwy()
	r.until(20, "réouverture", open)
}

func TestClosedDeparture(t *testing.T) {
	r := newRig(t, "hold")
	r.e.toggleRwy()
	r.hear("Batumi Tower, Colt 1-1, ready for departure")
	r.want("closed for repairs")
	r.now = r.now.Add(46 * time.Minute)
	r.e.Tr.Own.Seen = r.now
	r.until(20, "réouverture", r.said("runway 31 open, report ready"))
	r.hear("Colt 1-1, ready for departure")
	r.want("cleared for takeoff")
}

func TestBombedRunway(t *testing.T) {
	e := newEngine(batumi)
	mid := batumi.Center()
	if e.bombed(mid.Add(Vec{0, 900}).Add(Vec{900, 0}), batumi) || e.shut(batumi) != nil {
		t.Error("une bombe à côté ne ferme rien")
	}
	if !e.bombed(mid, batumi) || e.shut(batumi) == nil {
		t.Error("une bombe sur la piste la ferme")
	}
	for n, want := range map[string]bool{"weapons.bombs.Mk_82": true, "GBU_12": true, "FAB_250": true, "AIM_120C": false, "HYDRA_70_M151": false, "weapons.shells.M61": false} {
		if reBomb.MatchString(n) != want {
			t.Error(n)
		}
	}
}

func TestWreck(t *testing.T) {
	r := newRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, inbound for landing")
	said := r.said("disabled aircraft on the runway")
	r.until(140, "épave repérée", func() bool {
		r.put("w", "Su-25T", "", batumi.Center(), 33, 0, 0)
		return said()
	})
	r.until(40, "réouverture", r.said("open"))
}

// Plusieurs pistes : l'autre prend la suite.
func TestClosedOther(t *testing.T) {
	f := fieldNamed("Nevada", "Nellis")
	e := newEngine(f)
	now := time.Unix(1e9, 0)
	e.Now = func() time.Time { return now }
	var out string
	e.Out = func(p *Pilot, s string) { heardMsg(p, s); out = s }
	p := e.Pilot("own", "Colt 1-1")
	lat, lon := f.Geo(f.Center().Add(Vec{0, 20 * nm}))
	for i := range 4 {
		e.Tr.SetOwn(Obs{ID: "1", Type: "F-16C_50", Lat: lat - float64(i)*0.001, Lon: lon, AltM: 2500, AGLm: 1800}, now)
		now = now.Add(time.Second)
	}
	e.toggleRwy()
	e.Hear(p, "Nellis Tower, Colt 1-1, inbound for landing")
	if !strings.Contains(out, "closed") || !strings.Contains(out, "expect runway") || e.F == f {
		t.Error(out, e.F.RwyA)
	}
}

func TestReach(t *testing.T) {
	e := newEngine(batumi)
	e.Range, e.onAir = true, true
	at := func(d, alt float64, hdg float64) float64 {
		lat, lon := batumi.Geo(batumi.Center().Add(dirVec(hdg).Mul(d * nm)))
		e.Tr.Own = nil
		e.Tr.SetOwn(Obs{ID: "1", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: alt * ft, AGLm: 500}, time.Now())
		return e.signal(svcTower)
	}
	if q := at(5, 300, 300); q != 1 {
		t.Error("près du terrain :", q)
	}
	if q := at(60, 20000, 300); q != 1 {
		t.Error("60 milles en mer, haut :", q)
	}
	if q := at(70, 300, 300); q != 0 {
		t.Error("70 milles en mer, bas :", q)
	}
	if q := at(60, 7000, 120); q > 0.6 {
		t.Error("derrière les montagnes :", q)
	}
	said := ""
	e.Out = func(p *Pilot, s string) { said = s }
	lost := false
	e.Lost = func(*Pilot) { lost = true }
	at(70, 300, 300)
	p := e.Pilot("own", "Colt 1-1")
	if why := e.Receive(p, "Batumi Tower, Colt 1-1, radio check", batumi.Freqs(svcTower)[:1]); why != tooFar || said != "" {
		t.Error(why, said)
	}
	p.Svc = svcTower
	if e.say(p, "", "", "test"); said != "" || !lost {
		t.Error("réponse entendue hors de portée")
	}
	x := make([]float32, 8000)
	for i, v := range weaken(x, 8000, 0.2, 1) {
		if math.Abs(float64(v)) > 0.2 {
			t.Fatal("souffle trop fort", i, v)
		}
	}
}

func TestSlips(t *testing.T) {
	e := newEngine(batumi)
	now := time.Unix(1e9, 0)
	e.Now = func() time.Time { return now }
	p := e.Pilot("own", "Colt 1-1")
	for _, x := range []struct {
		kind     int
		in, want string
	}{
		{0, "Colt 1-1, runway 13, cleared for takeoff.", "Colt 1-1, runway 31, correction, runway 13, cleared for takeoff."},
		{0, "Colt 1-1, transpondez 2305.", "Colt 1-1, transpondez 2350, correction, transpondez 2305."},
		{1, "Colt 1-1, taxi to parking.", "Colt 1-2, correction, Colt 1-1, taxi to parking."},
		{0, "Colt 1-1, roger.", "Colt 1-1, roger."},
	} {
		if s := e.slipAs(p, x.in, x.kind); s != x.want {
			t.Errorf("%q", s)
		}
	}
	if s := e.slipAs(p, "Colt 1-1, taxi, QNH 998 hectopascals.", 2); s != "Colt 1-1, taxi, QNH 1008." || p.fix != "correction, QNH 998 hectopascals" {
		t.Error(s, p.fix)
	}
	said := ""
	e.Out = func(p *Pilot, s string) { heardMsg(p, s); said = s }
	if !e.caught(p, "qnh 1008") || !strings.Contains(said, "my mistake, correction, QNH 998") {
		t.Error(said)
	}
	// Jamais dans l'urgence.
	e.Slips = true
	for range 400 {
		if s := e.slip(p, "Colt 1-1, go around, runway 13."); strings.Contains(s, "correction") {
			t.Fatal(s)
		}
	}
	n := 0
	for range 400 {
		if s := e.slip(p, "Colt 1-1, runway 13, line up."); strings.Contains(s, "correction") {
			n++
		}
	}
	if n != 1 {
		t.Error("une erreur au plus toutes les 6 minutes :", n)
	}
}

func TestShiftChange(t *testing.T) {
	r := newRig(t, "inbound")
	r.e.Relief = true
	r.hear("Batumi Tower, Colt 1-1, request airfield information")
	r.run(3)
	v := r.e.seatVoice(r.p)
	r.e.Air.shifts[seatKey(r.e, r.p.Svc)].at = r.now
	r.until(60, "relève", r.said("new controller on this frequency"))
	if r.e.seatVoice(r.p) == v {
		t.Error("la voix n'a pas changé")
	}
}
