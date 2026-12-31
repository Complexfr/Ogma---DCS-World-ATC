package app

import (
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
)

func TestExercise(t *testing.T) {
	a := &App{dir: t.TempDir(), e: atc.New(geo.Batumi), sim: sim.New(geo.Batumi), speech: make(chan speech, 50)}
	a.cfg = Config{Callsign: "Colt 1-1", Source: "sim", Moods: true}
	a.e.Pilot("own", "Colt 1-1")
	a.e.Out = func(p *model.Pilot, s string) { t.Log(s) }
	a.e.Grade = func(p *model.Pilot, g model.Grade) { a.run.n, a.run.sum = a.run.n+1, a.run.sum+g.Score }
	now := time.Now()
	a.e.Now = func() time.Time { return now }
	a.e.Did = map[string]bool{}
	i := 1 // traffic pattern
	a.run = &Run{ex: &exercises[i], done: map[string]bool{}, start: now}
	a.sim.Place("downwind")
	say := map[int]string{3: "Batumi Tower, Colt 1-1, downwind runway 13, touch down full stop", 45: "Colt 1-1, final runway 13, full stop"}
	for s := 0; s < 500 && !a.run.over; s++ {
		for k := 0; k < 4; k++ {
			now = now.Add(250 * time.Millisecond)
			a.sim.Step(0.25, a.e.Pilots["own"])
			a.sim.Feed(a.e, now)
		}
		a.e.Tick()
		if x := say[s]; x != "" {
			a.e.Hear(a.e.Pilots["own"], x)
		}
		a.watchExercise(now)
	}
	t.Log(a.run.Result, a.run.done)
	if !a.run.over || a.run.Score < 8 {
		t.Error("exercise not finished")
	}
	for _, x := range exercises { // valid starting situations
		a.sim.Place(x.Place)
		a.sim.Scenario(x.Traffic)
	}
}
