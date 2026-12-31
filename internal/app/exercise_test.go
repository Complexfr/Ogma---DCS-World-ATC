package app

import (
	"testing"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/app/play"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
)

func TestExercise(t *testing.T) {
	a := emptyApp()
	a.Dir = t.TempDir()
	a.E = atc.New(geo.Batumi)
	a.Sim = sim.New(geo.Batumi)
	a.Speech = make(chan core.Speech, 50)
	a.Cfg = core.Config{Callsign: "Colt 1-1", Source: "sim", Moods: true}
	a.E.Pilot("own", "Colt 1-1")
	a.E.Out = func(p *model.Pilot, s string) { t.Log(s) }
	a.E.Grade = func(p *model.Pilot, g model.Grade) {
		a.Exercises.Run.N, a.Exercises.Run.Sum = a.Exercises.Run.N+1, a.Exercises.Run.Sum+g.Score
	}
	now := time.Now()
	a.E.Now = func() time.Time { return now }
	a.E.Did = map[string]bool{}
	i := 1 // traffic pattern
	a.Exercises.Run = &play.Run{Ex: &play.ExerciseList[i], Done: map[string]bool{}, Start: now}
	a.Sim.Place("downwind")
	say := map[int]string{3: "Batumi Tower, Colt 1-1, downwind runway 13, touch down full stop", 45: "Colt 1-1, final runway 13, full stop"}
	for s := 0; s < 500 && !a.Exercises.Run.Over; s++ {
		for k := 0; k < 4; k++ {
			now = now.Add(250 * time.Millisecond)
			a.Sim.Step(0.25, a.E.Pilots["own"])
			a.Sim.Feed(a.E, now)
		}
		a.E.Tick()
		if x := say[s]; x != "" {
			a.E.Hear(a.E.Pilots["own"], x)
		}
		a.Exercises.WatchExercise(now)
	}
	t.Log(a.Exercises.Run.Result, a.Exercises.Run.Done)
	if !a.Exercises.Run.Over || a.Exercises.Run.Score < 8 {
		t.Error("exercise not finished")
	}
	for _, x := range play.ExerciseList { // valid starting situations
		a.Sim.Place(x.Place)
		a.Sim.Scenario(x.Traffic)
	}
}
