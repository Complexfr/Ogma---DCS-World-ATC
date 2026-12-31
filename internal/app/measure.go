package app

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// spoke is called at the end of an ATC message to this pilot (lock held).
func (a *App) spoke(p *model.Pilot) {
	now := time.Now()
	if a.ends = append(a.ends, now); len(a.ends) > 6 {
		a.ends = a.ends[1:]
	}
	a.wait = nil
	if f := a.fl; f != nil && p.Due(a.e.Now()) {
		for i := len(f.Lines) - 1; i >= 0; i-- {
			if f.Lines[i].Who == "atc" {
				a.wait = &analysis.Waiting{At: now, F: f, N: i}
				break
			}
		}
	}
}

// voiced adds the measurements to the message the pilot just said.
func (a *App) voiced(m analysis.VoiceMeta) {
	f := a.fl
	if f == nil || len(f.Lines) == 0 || f.Lines[len(f.Lines)-1].Who != "moi" {
		return
	}
	x := &f.Lines[len(f.Lines)-1]
	x.Dur, x.Gap, x.Over = math.Round(m.Dur*10)/10, math.Round(m.Gap*100)/100, m.Over
	for i := len(a.ends) - 1; i >= 0; i-- {
		if d := m.At.Sub(a.ends[i]); d >= 0 {
			if d < analysis.AnswerIn {
				x.React = max(0.1, math.Round(d.Seconds()*10)/10)
			}
			a.ends = a.ends[i+1:]
			break
		}
	}
}

// loadTick counts the time spent in each phase and the instructions left
// unanswered, once per second (lock held).
func (a *App) loadTick(now time.Time) {
	f := a.fl
	if f == nil {
		return
	}
	if w := a.wait; w != nil && !a.talking && now.Sub(w.At) > analysis.AnswerIn+5*time.Second {
		if a.wait = nil; w.F == f && w.N < len(f.Lines) {
			f.Lines[w.N].Mute, f.Dirty = true, true
		}
	}
	if o := a.e.Tr.Own; o != nil && !a.paused && now.Sub(o.Seen) < 5*time.Second {
		if f.Time == nil {
			f.Time = map[string]int{}
		}
		ph := a.legNow()
		if f.Time[ph]++; f.Time[ph]%30 == 0 {
			f.Dirty = true
		}
		a.trail(f, o)
	}
}

// legNow returns the current flight phase, empty without a position.
func (a *App) legNow() string {
	e, o := a.e, a.e.Tr.Own
	if o == nil {
		return ""
	}
	p := e.Pilots["own"]
	if p == nil {
		p = &model.Pilot{}
	}
	if o.Ground {
		switch {
		case o.OnRunway(e.F) && (p.Phase == model.PhLineup || p.Phase == model.PhTakeoff):
			return "depart"
		case o.OnRunway(e.F) && o.GS > 40 && (p.Phase == model.PhCleared || p.Phase == model.PhRollout || p.Phase == model.PhPattern):
			return "finale"
		}
		return "sol"
	}
	leg, best := "", math.Inf(1)
	for _, r := range []string{e.F.RwyA, e.F.RwyB} {
		if l, d := o.Leg(e.F, r); l != "" && d < best && (l != "final" || d < 5*geo.Nm) {
			leg, best = l, d
		}
	}
	far := o.Pos.Sub(e.F.Center()).Len()
	if e.SideLast != "" && e.Now().Sub(e.SideAt) < 90*time.Second {
		switch e.SideLast {
		case station.Marshal, station.BoatApp:
			return "approche"
		case station.Boat:
			if e.CV.Phase == carrier.CvBall {
				return "finale"
			}
			return "tour"
		case station.Awacs, station.Jtac, station.Range:
			return "mission"
		}
	}
	out := p.Phase == model.PhTakeoff || p.Phase == model.PhDep
	switch {
	case out && leg != "downwind" && leg != "base" && far < 10*geo.Nm:
		return "depart"
	case leg == "final" && !out:
		return "finale"
	case leg != "" && !(p.Phase == model.PhDep && far > 3*geo.Nm), p.Phase == model.PhPattern || p.Phase == model.PhCleared:
		return "tour"
	case p.Phase == model.PhInbound || p.Svc == station.Approach && !out:
		return "approche"
	}
	return "route"
}

func readFlight(p string) *analysis.Flight {
	var f analysis.Flight
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, &f) != nil {
		return nil
	}
	return &f
}

// report returns the review of a flight, compared with the previous ones.
func (a *App) report(id string) any {
	a.mu.Lock()
	a.saveFlight()
	a.mu.Unlock()
	l := store.FlightFiles(a.dir, ".json")
	i := slices.IndexFunc(l, func(p string) bool { return strings.TrimSuffix(filepath.Base(p), ".json") == id })
	if i < 0 {
		return map[string]string{"error": "Vol introuvable."}
	}
	f := readFlight(l[i])
	if f == nil {
		return map[string]string{"error": "Ce vol est illisible."}
	}
	r := analysis.Analyse(f)
	hist, past, seen := []analysis.Trend{}, map[string][]float64{}, 0
	point := func(f *analysis.Flight, r *analysis.Report) analysis.Trend {
		t := analysis.Trend{ID: f.ID, Score: f.Score, React: r.React, Load: -1}
		if h := r.Heaviest(); h != nil {
			t.Load = h.Load
		}
		return t
	}
	for j := i - 1; j >= 0 && len(hist) < 11; j-- {
		o := readFlight(l[j])
		if o == nil || o.Said < 3 {
			continue
		}
		q := analysis.Analyse(o)
		hist = append(hist, point(o, &q))
		if seen++; seen <= 5 {
			for _, s := range q.Skills {
				past[s.Key] = append(past[s.Key], s.Score)
			}
		}
	}
	slices.Reverse(hist)
	hist = append(hist, point(f, &r))
	for k := range r.Skills {
		if v := past[r.Skills[k].Key]; len(v) > 0 {
			s := 0.0
			for _, x := range v {
				s += x
			}
			r.Skills[k].Past = math.Round(s/float64(len(v))*10) / 10
		}
	}
	_, err := os.Stat(trailPath(a.dir, id))
	return map[string]any{"report": r, "trend": hist, "replay": err == nil}
}
