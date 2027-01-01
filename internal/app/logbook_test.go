package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/traffic"
)

func logApp(t *testing.T) *App {
	a := emptyApp()
	a.Dir = t.TempDir()
	a.E = atc.New(geo.Batumi)
	a.Sim = sim.New(geo.Batumi)
	a.Speech = make(chan core.Speech, 50)
	a.Plane = "FA-18C_hornet"
	a.Cfg = core.Config{Callsign: "Colt 1-1", Source: "dcs"}
	a.Logbooks.Lb = analysis.LoadLogbook(store.DataFile(a.Dir, "logbook.json"))
	a.E.Pilot("own", "Colt 1-1")
	return a
}

// A complete traffic pattern, with the radio, goes into the logbook.
func TestLogbookCircuit(t *testing.T) {
	a := logApp(t)
	a.E.Grade = func(p *model.Pilot, g model.Grade) { a.Reviews.Graded(g) }
	now := time.Now()
	a.E.Now = func() time.Time { return now }
	a.Session.Flight()
	a.Sim.Place("downwind")
	say := map[int]string{3: "Batumi Tower, Colt 1-1, downwind runway 13, touch down full stop", 45: "Colt 1-1, final runway 13, full stop"}
	for s := 0; s < 500 && len(a.Logbooks.Lb.L) == 0; s++ {
		for k := 0; k < 4; k++ {
			now = now.Add(250 * time.Millisecond)
			a.Sim.Step(0.25, a.E.Pilots["own"])
			a.Sim.Feed(a.E, now)
			a.Reviews.WatchFlight()
		}
		a.E.Tick()
		if x := say[s]; x != "" {
			a.E.Hear(a.E.Pilots["own"], x)
		}
		a.Logbooks.LogTick(now)
	}
	t.Log(a.Session.Fl.Lands, a.Logbooks.Leg, a.Own().Phase, a.E.Tr.Own.GS, a.E.Tr.Own.Ground, a.E.Tr.Own.VS)
	if len(a.Logbooks.Lb.L) != 1 || a.Logbooks.Lb.L[0].Kind != analysis.LbVFR || a.Logbooks.Lb.L[0].Score < 7 {
		t.Fatalf("%+v", a.Logbooks.Lb.L)
	}
	t.Logf("%+v", a.Logbooks.Lb.L[0])
	if b := analysis.LoadLogbook(store.DataFile(a.Dir, "logbook.json")); len(b.L) != 1 {
		t.Error("logbook not read back")
	}
}

func TestLogbookScores(t *testing.T) {
	a := logApp(t)
	a.Logbooks.LogLanding("Batumi", -200, 3)     // no radio: nothing
	a.Logbooks.Leg = analysis.Leg{Sum: 27, N: 3} // without clearance
	a.Logbooks.LogLanding("Batumi", -200, 3)
	if len(a.Logbooks.Lb.L) != 1 || a.Logbooks.Lb.L[0].Score >= config.Logbook.Pass || !strings.Contains(a.Logbooks.Lb.L[0].Text, "sans autorisation") {
		t.Fatalf("%+v", a.Logbooks.Lb.L)
	}
	for i := range 5 {
		a.Logbooks.Leg = analysis.Leg{Sum: 27, N: 3, Clear: true}
		a.Logbooks.LogLanding("Batumi", -200, 3)
		if a.Logbooks.Lb.State(analysis.Qualifs[0], time.Now()).Got != nil {
			t.Fatal("qualified on a single airfield, attempt", i)
		}
	}
	a.Logbooks.Leg = analysis.Leg{Sum: 27, N: 3, Clear: true}
	a.Logbooks.LogLanding("Kobuleti", -200, 3)
	s := a.Logbooks.Lb.State(analysis.Qualifs[0], time.Now())
	if s.Got == nil || s.Stale || !a.Logbooks.Lb.State(analysis.Qualifs[0], time.Now().AddDate(0, 6, 0)).Stale {
		t.Fatalf("%+v", s)
	}
	for range 3 {
		a.Logbooks.Leg = analysis.Leg{Sum: 24, N: 3, Clear: true, Ifr: true}
		a.Logbooks.LogLanding("Batumi", -300, 5)
	}
	if a.Logbooks.Lb.State(analysis.Qualifs[1], time.Now()).Got == nil {
		t.Error("IFR not qualified")
	}
	a.Cfg.Source = "sim"
	n := len(a.Logbooks.Lb.L)
	a.Logbooks.Leg = analysis.Leg{Sum: 27, N: 3, Clear: true}
	a.Logbooks.LogLanding("Batumi", -200, 3)
	if len(a.Logbooks.Lb.L) != n {
		t.Error("the simulation counts")
	}
	a.Cfg.Source = "dcs"
	for _, g := range []string{"O K pass", "fair pass", "no grade", ""} {
		a.Logbooks.Leg = analysis.Leg{Sum: 27, N: 3}
		a.Logbooks.LogTrap(carrier.Trap{Ship: "CVN_71", LSO: g, Case: 1})
		t.Logf("%+v", a.Logbooks.Lb.L[len(a.Logbooks.Lb.L)-1])
	}
	if a.Logbooks.Lb.State(analysis.Qualifs[2], time.Now()).Done != 2 {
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
		a.E.Tr.Own = o
		a.E.Tr.Others = map[string]*traffic.Track{"t": {ID: "t", Type: "KC135MPRS", GS: 284, AltFt: 20000, Trk: 90}, "u": {ID: "u", Type: "F-16C_50", GS: 285, AltFt: 20000, Trk: 90}}
		for s := 0; s < x.sec+100; s++ {
			now = now.Add(time.Second)
			if s == x.sec {
				o.Pos.X -= 3000
			}
			a.Logbooks.LogTanker(o, now)
		}
		if len(a.Logbooks.Lb.L) != x.n {
			t.Errorf("%+v : %+v", x, a.Logbooks.Lb.L)
		} else if x.n > 0 {
			t.Logf("%+v", a.Logbooks.Lb.L[0])
			if a.Logbooks.Lb.L[0].Score < 7 {
				t.Error("grade too low")
			}
		}
	}
}
