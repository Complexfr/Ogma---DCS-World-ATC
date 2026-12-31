package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// A full flight: phases, delays, unanswered instruction, instructor, replay.
func TestDebriefFlow(t *testing.T) {
	a := newApp(t.TempDir())
	now := time.Now()
	a.e.Now = func() time.Time { return now }
	p := a.own()
	a.hear("Batumi Ground, Colt 1-1, request taxi", "")
	a.ends = nil
	p.LastAt, p.TalkAt = now, now.Add(-time.Second)
	if !p.Due(now) {
		t.Fatalf("nothing to read back after %q", p.Last)
	}
	a.spoke(p)
	if a.wait == nil {
		t.Fatal("the instruction is not waiting for a reply")
	}
	a.hearVoice("runway 13, taxi, Colt 1-1", "", nil, false, &analysis.VoiceMeta{At: time.Now().Add(4 * time.Second), Dur: 2, Gap: 0.1})
	x := a.fl.Lines
	var own *analysis.FlightLine
	for i := range x {
		if x[i].Who == "moi" {
			own = &x[i]
		}
	}
	if own.React < 3.9 || own.React > 4.2 || !own.Echo || a.wait != nil && a.wait.At.Before(now) {
		t.Errorf("reply: %+v", own)
	}
	// No reply.
	p.LastAt, p.TalkAt = now, now.Add(-time.Second)
	a.fl.Lines = append(a.fl.Lines, analysis.FlightLine{Who: "atc", Text: "taxi"})
	a.spoke(p)
	if a.wait == nil {
		t.Fatal("not waiting")
	}
	a.loadTick(now.Add(time.Minute))
	if !a.fl.Lines[a.fl.Said*0+len(a.fl.Lines)-1].Mute {
		t.Error("unanswered instruction not seen")
	}

	// Flight, then stop: the instructor speaks once.
	o := &traffic.Track{ID: "own", GS: 150, AltFt: 1500, Pos: a.e.F.Center().Add(geo.Vec{X: 0, Y: 3000})}
	a.e.Tr.Own = o
	c := now
	fly := func(sec int) {
		for range sec {
			c = c.Add(time.Second)
			for len(a.speech) > 0 {
				<-a.speech
			}
			a.coachTick(o, c)
		}
	}
	fly(200)
	o.Ground, o.GS, o.Pos = true, 0, geo.Vec{X: 4000, Y: 4000}
	fly(60)
	if len(a.fl.Coach) < 2 || !strings.HasPrefix(a.fl.Coach[0], "Débriefing") {
		t.Errorf("instructor: %q", a.fl.Coach)
	}
	n := len(a.log)
	fly(60)
	if len(a.log) != n {
		t.Error("the instructor repeats itself")
	}
	a.fl.Coach, a.cfg.Coach = nil, false
	o.Ground = false
	fly(200)
	o.Ground = true
	fly(60)
	if len(a.log) != n || len(a.fl.Coach) == 0 {
		t.Error("instructor off: it must stay silent, the written review remains")
	}

	// Replay.
	for i := range 20 {
		o.Ground, o.Pos.X = false, float64(i)*200
		a.trail(a.fl, o)
		a.fl.Trail.At = time.Time{}
	}
	id := a.fl.ID
	v := a.replay(id)
	if l, _ := v["own"].([][6]float64); len(l) != 20 {
		t.Errorf("replay: %v", v["error"])
	}
	if a.replay("../config")["error"] == nil {
		t.Error("path accepted outside the folder")
	}
	if m, _ := a.report(id).(map[string]any); m == nil || m["replay"] != true {
		t.Error("the review does not mention the replay")
	}
	a.clearFlights()
	if a.replay(id)["error"] == nil {
		t.Error("track not deleted")
	}
}

func TestLegNow(t *testing.T) {
	a := newApp(t.TempDir())
	f, p := a.e.F, a.own()
	r := f.RwyA
	h := f.RwyHdg(r)
	in, side := geo.DirVec(h), geo.DirVec(h+90)
	thr := f.Center().Add(in.Mul(-f.Length / 2))
	at := func(back, right, trk, gs, alt float64, ground bool) *traffic.Track {
		return &traffic.Track{ID: "own", Pos: thr.Add(in.Mul(-back)).Add(side.Mul(right)), Trk: trk, GS: gs, AltFt: alt, Ground: ground}
	}
	for _, c := range []struct {
		o     *traffic.Track
		phase string
		want  string
	}{
		{nil, model.PhNew, ""},
		{at(0, 900, h, 0, 0, true), model.PhTaxi, "sol"},
		{at(-300, 0, h, 0, 0, true), model.PhLineup, "depart"},
		{at(-1500, 0, h, 100, 0, true), model.PhRollout, "finale"},
		{at(-4*geo.Nm, 0, h, 250, 2000, false), model.PhTakeoff, "depart"},
		{at(0, 1.5*geo.Nm, h+180, 220, 1500, false), model.PhPattern, "tour"},
		{at(3*geo.Nm, 0, h, 150, 900, false), model.PhCleared, "finale"},
		{at(20*geo.Nm, 5*geo.Nm, h, 300, 6000, false), model.PhInbound, "approche"},
		{at(60*geo.Nm, 5*geo.Nm, h, 300, 20000, false), model.PhLeft, "route"},
	} {
		a.e.Tr.Own, p.Phase = c.o, c.phase
		if got := a.legNow(); got != c.want {
			t.Errorf("phase %s: %q, want %q", c.phase, got, c.want)
		}
	}
	a.e.SideLast, a.e.SideAt = station.Awacs, a.e.Now()
	if got := a.legNow(); got != "mission" {
		t.Errorf("with AWACS: %q", got)
	}
}
