package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestMeasureVoice(t *testing.T) {
	press := time.Now()
	var pcm []float32
	add := func(sec float64, amp float64) {
		for i := range int(sec * micRate) {
			pcm = append(pcm, float32(amp*math.Sin(float64(i)*0.2)+0.001*math.Sin(float64(i)*0.9)))
		}
	}
	add(0.5, 0)
	add(1, 0.2)
	add(0.1, 0) // articulation: not a pause
	add(0.9, 0.2)
	add(1, 0)
	add(1, 0.2)
	add(0.4, 0)
	m := measureVoice(pcm, micRate, press)
	if d := m.at.Sub(press).Seconds(); math.Abs(d-0.5) > 0.05 {
		t.Errorf("start at %.2f s", d)
	}
	if math.Abs(m.dur-4) > 0.08 || math.Abs(m.gap-0.25) > 0.03 {
		t.Errorf("duration %.2f, pauses %.2f", m.dur, m.gap)
	}
	for _, x := range [][]float32{nil, make([]float32, 100), make([]float32, 16000)} {
		if m := measureVoice(x, micRate, press); m.dur != 0 || math.IsNaN(m.gap) {
			t.Errorf("silence: %+v", m)
		}
	}
}

func fakeFlight() *Flight {
	f := &Flight{ID: "2026-12-26 10-00-00", Time: map[string]int{"sol": 200, "tour": 240, "finale": 60}}
	at := time.Date(2026, 12, 26, 23, 58, 0, 0, time.UTC)
	add := func(ph string, react float64, keys ...string) {
		at = at.Add(20 * time.Second)
		f.Lines = append(f.Lines, flightLine{Time: at.Format("15:04:05"), Who: "atc", Text: "runway 13", Ph: ph})
		g := &Grade{Score: 10 - 2*len(keys), Keys: keys, Echo: true}
		for range keys {
			g.Tips = append(g.Tips, "conseil")
		}
		at = at.Add(5 * time.Second)
		f.Lines = append(f.Lines, flightLine{Time: at.Format("15:04:05"), Who: "moi", Text: "runway 13", Ph: ph, Grade: g, React: react, Dur: 2, Gap: 0.05})
		f.Said++
	}
	add("sol", 2)
	add("sol", 2.5)
	add("sol", 3)
	add("sol", 2)
	add("tour", 7, "collationnement")
	add("tour", 9, "collationnement")
	add("tour", 8)
	return f
}

func TestAnalyse(t *testing.T) {
	f := fakeFlight()
	r := analyse(f)
	if r.NR != 7 || r.React != 3 {
		t.Errorf("reaction %.1f over %d", r.React, r.NR)
	}
	if h := r.heaviest(); h == nil || h.Key != "tour" || h.Load < 40 {
		t.Errorf("heaviest phase: %+v", h)
	}
	if s := r.slowest(); s == nil || s.Key != "tour" || s.React != 8 {
		t.Errorf("slowest phase: %+v", s)
	}
	for _, x := range r.Reacts {
		if x.T < 0 || x.T > 400 {
			t.Errorf("midnight handled wrong: %d", x.T)
		}
	}
	var good, bad []string
	for _, x := range r.Good {
		good = append(good, x.Title)
	}
	for _, x := range r.Bad {
		bad = append(bad, x.Title)
	}
	if !strings.Contains(strings.Join(good, ","), "Indicatif") || !strings.Contains(strings.Join(bad, ","), "tour de piste") {
		t.Errorf("strong %v, weak %v", good, bad)
	}
	for _, s := range r.Skills {
		if s.Key == "collationnement" && math.Abs(s.Score-7.1) > 0.05 {
			t.Errorf("readback %.1f", s.Score)
		}
	}
	// Two unanswered instructions: workload goes up, the score goes down.
	f.Lines[0].Mute, f.Lines[2].Mute = true, true
	q := analyse(f)
	if q.Mute != 2 || q.Phases[0].Load <= r.Phases[0].Load {
		t.Errorf("unanswered: %d, workload %d then %d", q.Mute, r.Phases[0].Load, q.Phases[0].Load)
	}
	// Flight from an old version, or empty: nothing made up.
	if r := analyse(&Flight{}); len(r.Skills)+len(r.Phases)+len(r.Bad) != 0 {
		t.Errorf("empty flight: %+v", r)
	}
}

// A full flight: phases, delays, unanswered instruction, instructor, replay.
func TestDebriefFlow(t *testing.T) {
	a := newApp(t.TempDir())
	now := time.Now()
	a.e.Now = func() time.Time { return now }
	p := a.own()
	a.hear("Batumi Ground, Colt 1-1, request taxi", "")
	a.ends = nil
	p.lastAt, p.talkAt = now, now.Add(-time.Second)
	if !p.due(now) {
		t.Fatalf("nothing to read back after %q", p.last)
	}
	a.spoke(p)
	if a.wait == nil {
		t.Fatal("the instruction is not waiting for a reply")
	}
	a.hearVoice("runway 13, taxi, Colt 1-1", "", nil, false, &voiceMeta{at: time.Now().Add(4 * time.Second), dur: 2, gap: 0.1})
	x := a.fl.Lines
	var own *flightLine
	for i := range x {
		if x[i].Who == "moi" {
			own = &x[i]
		}
	}
	if own.React < 3.9 || own.React > 4.2 || !own.Echo || a.wait != nil && a.wait.at.Before(now) {
		t.Errorf("reply: %+v", own)
	}
	// No reply.
	p.lastAt, p.talkAt = now, now.Add(-time.Second)
	a.fl.Lines = append(a.fl.Lines, flightLine{Who: "atc", Text: "taxi"})
	a.spoke(p)
	if a.wait == nil {
		t.Fatal("not waiting")
	}
	a.loadTick(now.Add(time.Minute))
	if !a.fl.Lines[a.fl.Said*0+len(a.fl.Lines)-1].Mute {
		t.Error("unanswered instruction not seen")
	}

	// Flight, then stop: the instructor speaks once.
	o := &Track{ID: "own", GS: 150, AltFt: 1500, Pos: a.e.F.Center().Add(Vec{0, 3000})}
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
	o.Ground, o.GS, o.Pos = true, 0, Vec{4000, 4000}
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
		a.fl.trail.at = time.Time{}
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
	in, side := dirVec(h), dirVec(h+90)
	thr := f.Center().Add(in.Mul(-f.Length / 2))
	at := func(back, right, trk, gs, alt float64, ground bool) *Track {
		return &Track{ID: "own", Pos: thr.Add(in.Mul(-back)).Add(side.Mul(right)), Trk: trk, GS: gs, AltFt: alt, Ground: ground}
	}
	for _, c := range []struct {
		o     *Track
		phase string
		want  string
	}{
		{nil, phNew, ""},
		{at(0, 900, h, 0, 0, true), phTaxi, "sol"},
		{at(-300, 0, h, 0, 0, true), phLineup, "depart"},
		{at(-1500, 0, h, 100, 0, true), phRollout, "finale"},
		{at(-4*nm, 0, h, 250, 2000, false), phTakeoff, "depart"},
		{at(0, 1.5*nm, h+180, 220, 1500, false), phPattern, "tour"},
		{at(3*nm, 0, h, 150, 900, false), phCleared, "finale"},
		{at(20*nm, 5*nm, h, 300, 6000, false), phInbound, "approche"},
		{at(60*nm, 5*nm, h, 300, 20000, false), phLeft, "route"},
	} {
		a.e.Tr.Own, p.Phase = c.o, c.phase
		if got := a.legNow(); got != c.want {
			t.Errorf("phase %s: %q, want %q", c.phase, got, c.want)
		}
	}
	a.e.sideLast, a.e.sideAt = svcAwacs, a.e.Now()
	if got := a.legNow(); got != "mission" {
		t.Errorf("with AWACS: %q", got)
	}
}
