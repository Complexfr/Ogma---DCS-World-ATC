package analysis

import (
	"math"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
)

func fakeFlight() *Flight {
	f := &Flight{ID: "2026-12-26 10-00-00", Time: map[string]int{"sol": 200, "tour": 240, "finale": 60}}
	at := time.Date(2026, 12, 26, 23, 58, 0, 0, time.UTC)
	add := func(ph string, react float64, keys ...string) {
		at = at.Add(20 * time.Second)
		f.Lines = append(f.Lines, FlightLine{Time: at.Format("15:04:05"), Who: "atc", Text: "runway 13", Ph: ph})
		g := &model.Grade{Score: 10 - 2*len(keys), Keys: keys, Echo: true}
		for range keys {
			g.Tips = append(g.Tips, "conseil")
		}
		at = at.Add(5 * time.Second)
		f.Lines = append(f.Lines, FlightLine{Time: at.Format("15:04:05"), Who: "moi", Text: "runway 13", Ph: ph, Grade: g, React: react, Dur: 2, Gap: 0.05})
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
	r := Analyse(f)
	if r.NR != 7 || r.React != 3 {
		t.Errorf("reaction %.1f over %d", r.React, r.NR)
	}
	if h := r.Heaviest(); h == nil || h.Key != "tour" || h.Load < 40 {
		t.Errorf("heaviest phase: %+v", h)
	}
	if s := r.Slowest(); s == nil || s.Key != "tour" || s.React != 8 {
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
	q := Analyse(f)
	if q.Mute != 2 || q.Phases[0].Load <= r.Phases[0].Load {
		t.Errorf("unanswered: %d, workload %d then %d", q.Mute, r.Phases[0].Load, q.Phases[0].Load)
	}
	// Flight from an old version, or empty: nothing made up.
	if r := Analyse(&Flight{}); len(r.Skills)+len(r.Phases)+len(r.Bad) != 0 {
		t.Errorf("empty flight: %+v", r)
	}
}
