package main

import (
	"strings"
	"testing"
	"time"
)

func logApp(t *testing.T) *App {
	a := &App{dir: t.TempDir(), e: newEngine(batumi), sim: newSim(batumi), speech: make(chan speech, 50), plane: "FA-18C_hornet"}
	a.cfg = Config{Callsign: "Colt 1-1", Source: "dcs"}
	a.lb = loadLogbook(a.dir)
	a.e.Pilot("own", "Colt 1-1")
	return a
}

// A complete traffic pattern, with the radio, goes into the logbook.
func TestLogbookCircuit(t *testing.T) {
	a := logApp(t)
	a.e.Grade = func(p *Pilot, g Grade) { a.graded(g) }
	now := time.Now()
	a.e.Now = func() time.Time { return now }
	a.flight()
	a.sim.Place("downwind")
	say := map[int]string{3: "Batumi Tower, Colt 1-1, downwind runway 13, touch down full stop", 45: "Colt 1-1, final runway 13, full stop"}
	for s := 0; s < 500 && len(a.lb.l) == 0; s++ {
		for k := 0; k < 4; k++ {
			now = now.Add(250 * time.Millisecond)
			a.sim.Step(0.25, a.e.Pilots["own"])
			a.sim.Feed(a.e, now)
			a.watchFlight()
		}
		a.e.Tick()
		if x := say[s]; x != "" {
			a.e.Hear(a.e.Pilots["own"], x)
		}
		a.logTick(now)
	}
	t.Log(a.fl.Lands, a.leg, a.own().Phase, a.e.Tr.Own.GS, a.e.Tr.Own.Ground, a.e.Tr.Own.VS)
	if len(a.lb.l) != 1 || a.lb.l[0].Kind != lbVFR || a.lb.l[0].Score < 7 {
		t.Fatalf("%+v", a.lb.l)
	}
	t.Logf("%+v", a.lb.l[0])
	if b := loadLogbook(a.dir); len(b.l) != 1 {
		t.Error("logbook not read back")
	}
}

func TestLogbookScores(t *testing.T) {
	a := logApp(t)
	a.logLanding("Batumi", -200, 3) // no radio: nothing
	a.leg = leg{sum: 27, n: 3}      // without clearance
	a.logLanding("Batumi", -200, 3)
	if len(a.lb.l) != 1 || a.lb.l[0].Score >= lbPass || !strings.Contains(a.lb.l[0].Text, "sans autorisation") {
		t.Fatalf("%+v", a.lb.l)
	}
	for i := range 5 {
		a.leg = leg{sum: 27, n: 3, clear: true}
		a.logLanding("Batumi", -200, 3)
		if a.lb.state(qualifs[0], time.Now()).Got != nil {
			t.Fatal("qualified on a single airfield, attempt", i)
		}
	}
	a.leg = leg{sum: 27, n: 3, clear: true}
	a.logLanding("Kobuleti", -200, 3)
	s := a.lb.state(qualifs[0], time.Now())
	if s.Got == nil || s.Stale || !a.lb.state(qualifs[0], time.Now().AddDate(0, 6, 0)).Stale {
		t.Fatalf("%+v", s)
	}
	for range 3 {
		a.leg = leg{sum: 24, n: 3, clear: true, ifr: true}
		a.logLanding("Batumi", -300, 5)
	}
	if a.lb.state(qualifs[1], time.Now()).Got == nil {
		t.Error("IFR not qualified")
	}
	a.cfg.Source = "sim"
	n := len(a.lb.l)
	a.leg = leg{sum: 27, n: 3, clear: true}
	a.logLanding("Batumi", -200, 3)
	if len(a.lb.l) != n {
		t.Error("the simulation counts")
	}
	a.cfg.Source = "dcs"
	for _, g := range []string{"O K pass", "fair pass", "no grade", ""} {
		a.leg = leg{sum: 27, n: 3}
		a.logTrap(trap{Ship: "CVN_71", LSO: g, Case: 1})
		t.Logf("%+v", a.lb.l[len(a.lb.l)-1])
	}
	if a.lb.state(qualifs[2], time.Now()).Done != 2 {
		t.Error("carrier landings qualified")
	}
}

func TestLogbookTanker(t *testing.T) {
	for _, x := range []struct {
		back, up float64
		sec, n   int
	}{{25, 20, 130, 1}, {25, 20, 40, 0}, {400, 20, 200, 0}, {25, 500, 200, 0}} {
		a := logApp(t)
		now := time.Now()
		o := &Track{ID: "own", GS: 285, AltFt: 20000 - x.up, Trk: 90, Pos: Vec{X: -x.back}}
		a.e.Tr.Own = o
		a.e.Tr.Others = map[string]*Track{"t": {ID: "t", Type: "KC135MPRS", GS: 284, AltFt: 20000, Trk: 90}, "u": {ID: "u", Type: "F-16C_50", GS: 285, AltFt: 20000, Trk: 90}}
		for s := 0; s < x.sec+100; s++ {
			now = now.Add(time.Second)
			if s == x.sec {
				o.Pos.X -= 3000
			}
			a.logTanker(o, now)
		}
		if len(a.lb.l) != x.n {
			t.Errorf("%+v : %+v", x, a.lb.l)
		} else if x.n > 0 {
			t.Logf("%+v", a.lb.l[0])
			if a.lb.l[0].Score < 7 {
				t.Error("grade too low")
			}
		}
	}
}

// Paddles' grade can be read back from the phrase.
func TestPassMark(t *testing.T) {
	s := Pass{start: time.Now(), end: time.Now().Add(16 * time.Second), n: [3]int{4, 4, 4}}
	if m := s.mark(); m != "O K pass" {
		t.Errorf("%q", m)
	}
	s.glide = [3]float64{8, 8, 0}
	if m := s.mark(); m != "no grade" {
		t.Errorf("%q", m)
	}
	if m := (&Pass{}).mark(); m != "" {
		t.Errorf("%q", m)
	}
}
