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
	a.E.Now = func() time.Time { return now }
	p := a.Own()
	a.Voices.Hear("Batumi Ground, Colt 1-1, request taxi", "")
	a.Reviews.Ends = nil
	p.LastAt, p.TalkAt = now, now.Add(-time.Second)
	if !p.Due(now) {
		t.Fatalf("nothing to read back after %q", p.Last)
	}
	a.Reviews.Spoke(p)
	if a.Session.Wait == nil {
		t.Fatal("the instruction is not waiting for a reply")
	}
	a.Voices.HearVoice("runway 13, taxi, Colt 1-1", "", nil, false, &analysis.VoiceMeta{At: time.Now().Add(4 * time.Second), Dur: 2, Gap: 0.1})
	x := a.Session.Fl.Lines
	var own *analysis.FlightLine
	for i := range x {
		if x[i].Who == "moi" {
			own = &x[i]
		}
	}
	if own.React < 3.9 || own.React > 4.2 || !own.Echo || a.Session.Wait != nil && a.Session.Wait.At.Before(now) {
		t.Errorf("reply: %+v", own)
	}
	// No reply.
	p.LastAt, p.TalkAt = now, now.Add(-time.Second)
	a.Session.Fl.Lines = append(a.Session.Fl.Lines, analysis.FlightLine{Who: "atc", Text: "taxi"})
	a.Reviews.Spoke(p)
	if a.Session.Wait == nil {
		t.Fatal("not waiting")
	}
	a.Reviews.LoadTick(now.Add(time.Minute))
	if !a.Session.Fl.Lines[a.Session.Fl.Said*0+len(a.Session.Fl.Lines)-1].Mute {
		t.Error("unanswered instruction not seen")
	}

	// Flight, then stop: the instructor speaks once.
	o := &traffic.Track{ID: "own", GS: 150, AltFt: 1500, Pos: a.E.F.Center().Add(geo.Vec{X: 0, Y: 3000})}
	a.E.Tr.Own = o
	c := now
	fly := func(sec int) {
		for range sec {
			c = c.Add(time.Second)
			for len(a.Speech) > 0 {
				<-a.Speech
			}
			a.Coach.CoachTick(o, c)
		}
	}
	fly(200)
	o.Ground, o.GS, o.Pos = true, 0, geo.Vec{X: 4000, Y: 4000}
	fly(60)
	if len(a.Session.Fl.Coach) < 2 || !strings.HasPrefix(a.Session.Fl.Coach[0], "Débriefing") {
		t.Errorf("instructor: %q", a.Session.Fl.Coach)
	}
	n := len(a.Log)
	fly(60)
	if len(a.Log) != n {
		t.Error("the instructor repeats itself")
	}
	a.Session.Fl.Coach, a.Cfg.Coach = nil, false
	o.Ground = false
	fly(200)
	o.Ground = true
	fly(60)
	if len(a.Log) != n || len(a.Session.Fl.Coach) == 0 {
		t.Error("instructor off: it must stay silent, the written review remains")
	}

	// Replay.
	for i := range 20 {
		o.Ground, o.Pos.X = false, float64(i)*200
		a.Session.Trail(a.Session.Fl, o)
		a.Session.Fl.Trail.At = time.Time{}
	}
	id := a.Session.Fl.ID
	v := a.Recorder.Replay(id)
	if l, _ := v["own"].([][6]float64); len(l) != 20 {
		t.Errorf("replay: %v", v["error"])
	}
	if a.Recorder.Replay("../config")["error"] == nil {
		t.Error("path accepted outside the folder")
	}
	if m, _ := a.Reviews.Report(id).(map[string]any); m == nil || m["replay"] != true {
		t.Error("the review does not mention the replay")
	}
	a.Reviews.ClearFlights()
	if a.Recorder.Replay(id)["error"] == nil {
		t.Error("track not deleted")
	}
}

func TestLegNow(t *testing.T) {
	a := newApp(t.TempDir())
	f, p := a.E.F, a.Own()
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
		a.E.Tr.Own, p.Phase = c.o, c.phase
		if got := a.Session.LegNow(); got != c.want {
			t.Errorf("phase %s: %q, want %q", c.phase, got, c.want)
		}
	}
	a.E.SideLast, a.E.SideAt = station.Awacs, a.E.Now()
	if got := a.Session.LegNow(); got != "mission" {
		t.Errorf("with AWACS: %q", got)
	}
}
