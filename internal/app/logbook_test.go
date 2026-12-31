package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/traffic"
)

func logApp(t *testing.T) *App {
	a := &App{dir: t.TempDir(), e: atc.New(geo.Batumi), sim: sim.New(geo.Batumi), speech: make(chan speech, 50), plane: "FA-18C_hornet"}
	a.cfg = Config{Callsign: "Colt 1-1", Source: "dcs"}
	a.lb = analysis.LoadLogbook(store.DataFile(a.dir, "logbook.json"))
	a.e.Pilot("own", "Colt 1-1")
	return a
}

// A complete traffic pattern, with the radio, goes into the logbook.
func TestLogbookCircuit(t *testing.T) {
	a := logApp(t)
	a.e.Grade = func(p *model.Pilot, g model.Grade) { a.graded(g) }
	now := time.Now()
	a.e.Now = func() time.Time { return now }
	a.flight()
	a.sim.Place("downwind")
	say := map[int]string{3: "Batumi Tower, Colt 1-1, downwind runway 13, touch down full stop", 45: "Colt 1-1, final runway 13, full stop"}
	for s := 0; s < 500 && len(a.lb.L) == 0; s++ {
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
	if len(a.lb.L) != 1 || a.lb.L[0].Kind != analysis.LbVFR || a.lb.L[0].Score < 7 {
		t.Fatalf("%+v", a.lb.L)
	}
	t.Logf("%+v", a.lb.L[0])
	if b := analysis.LoadLogbook(store.DataFile(a.dir, "logbook.json")); len(b.L) != 1 {
		t.Error("logbook not read back")
	}
}

func TestLogbookScores(t *testing.T) {
	a := logApp(t)
	a.logLanding("Batumi", -200, 3)     // no radio: nothing
	a.leg = analysis.Leg{Sum: 27, N: 3} // without clearance
	a.logLanding("Batumi", -200, 3)
	if len(a.lb.L) != 1 || a.lb.L[0].Score >= analysis.LbPass || !strings.Contains(a.lb.L[0].Text, "sans autorisation") {
		t.Fatalf("%+v", a.lb.L)
	}
	for i := range 5 {
		a.leg = analysis.Leg{Sum: 27, N: 3, Clear: true}
		a.logLanding("Batumi", -200, 3)
		if a.lb.State(analysis.Qualifs[0], time.Now()).Got != nil {
			t.Fatal("qualified on a single airfield, attempt", i)
		}
	}
	a.leg = analysis.Leg{Sum: 27, N: 3, Clear: true}
	a.logLanding("Kobuleti", -200, 3)
	s := a.lb.State(analysis.Qualifs[0], time.Now())
	if s.Got == nil || s.Stale || !a.lb.State(analysis.Qualifs[0], time.Now().AddDate(0, 6, 0)).Stale {
		t.Fatalf("%+v", s)
	}
	for range 3 {
		a.leg = analysis.Leg{Sum: 24, N: 3, Clear: true, Ifr: true}
		a.logLanding("Batumi", -300, 5)
	}
	if a.lb.State(analysis.Qualifs[1], time.Now()).Got == nil {
		t.Error("IFR not qualified")
	}
	a.cfg.Source = "sim"
	n := len(a.lb.L)
	a.leg = analysis.Leg{Sum: 27, N: 3, Clear: true}
	a.logLanding("Batumi", -200, 3)
	if len(a.lb.L) != n {
		t.Error("the simulation counts")
	}
	a.cfg.Source = "dcs"
	for _, g := range []string{"O K pass", "fair pass", "no grade", ""} {
		a.leg = analysis.Leg{Sum: 27, N: 3}
		a.logTrap(carrier.Trap{Ship: "CVN_71", LSO: g, Case: 1})
		t.Logf("%+v", a.lb.L[len(a.lb.L)-1])
	}
	if a.lb.State(analysis.Qualifs[2], time.Now()).Done != 2 {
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
		o := &traffic.Track{ID: "own", GS: 285, AltFt: 20000 - x.up, Trk: 90, Pos: geo.Vec{X: -x.back}}
		a.e.Tr.Own = o
		a.e.Tr.Others = map[string]*traffic.Track{"t": {ID: "t", Type: "KC135MPRS", GS: 284, AltFt: 20000, Trk: 90}, "u": {ID: "u", Type: "F-16C_50", GS: 285, AltFt: 20000, Trk: 90}}
		for s := 0; s < x.sec+100; s++ {
			now = now.Add(time.Second)
			if s == x.sec {
				o.Pos.X -= 3000
			}
			a.logTanker(o, now)
		}
		if len(a.lb.L) != x.n {
			t.Errorf("%+v : %+v", x, a.lb.L)
		} else if x.n > 0 {
			t.Logf("%+v", a.lb.L[0])
			if a.lb.L[0].Score < 7 {
				t.Error("grade too low")
			}
		}
	}
}
