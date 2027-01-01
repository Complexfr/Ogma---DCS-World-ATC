package logs

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc/model"
)

// Reviews measures and grades the flight.
type Reviews struct {
	*core.Base
	Session  *Session
	Logbooks *Logbooks

	Coach  analysis.CoachState
	Ends   []time.Time // end times of the last ATC messages
	tips   []string    // tips on the last message
	tipsAt time.Time
}

// Spoke is called at the end of an ATC message to this pilot (lock held).
func (a *Reviews) Spoke(p *model.Pilot) {
	now := time.Now()
	if a.Ends = append(a.Ends, now); len(a.Ends) > 6 {
		a.Ends = a.Ends[1:]
	}
	a.Session.Wait = nil
	if f := a.Session.Fl; f != nil && p.Due(a.E.Now()) {
		for i := len(f.Lines) - 1; i >= 0; i-- {
			if f.Lines[i].Who == "atc" {
				a.Session.Wait = &analysis.Waiting{At: now, F: f, N: i}
				break
			}
		}
	}
}

// Voiced adds the measurements to the message the pilot just said.
func (a *Reviews) Voiced(m analysis.VoiceMeta) {
	f := a.Session.Fl
	if f == nil || len(f.Lines) == 0 || f.Lines[len(f.Lines)-1].Who != "moi" {
		return
	}
	x := &f.Lines[len(f.Lines)-1]
	x.Dur, x.Gap, x.Over = math.Round(m.Dur*10)/10, math.Round(m.Gap*100)/100, m.Over
	for i := len(a.Ends) - 1; i >= 0; i-- {
		if d := m.At.Sub(a.Ends[i]); d >= 0 {
			if d < config.Talk.AnswerIn {
				x.React = max(0.1, math.Round(d.Seconds()*10)/10)
			}
			a.Ends = a.Ends[i+1:]
			break
		}
	}
}

// LoadTick counts the time spent in each phase and the instructions left
// unanswered, once per second (lock held).
func (a *Reviews) LoadTick(now time.Time) {
	f := a.Session.Fl
	if f == nil {
		return
	}
	if w := a.Session.Wait; w != nil && !a.Talking && now.Sub(w.At) > config.Talk.AnswerIn+config.Review.AnswerMargin {
		if a.Session.Wait = nil; w.F == f && w.N < len(f.Lines) {
			f.Lines[w.N].Mute, f.Dirty = true, true
		}
	}
	if o := a.E.Tr.Own; o != nil && !a.Paused && now.Sub(o.Seen) < config.Dcs.Live {
		if f.Time == nil {
			f.Time = map[string]int{}
		}
		ph := a.Session.LegNow()
		if f.Time[ph]++; f.Time[ph]%30 == 0 {
			f.Dirty = true
		}
		a.Session.Trail(f, o)
	}
}

func readFlight(p string) *analysis.Flight {
	var f analysis.Flight
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, &f) != nil {
		return nil
	}
	return &f
}

// Report returns the review of a flight, compared with the previous ones.
func (a *Reviews) Report(id string) any {
	a.Mu.Lock()
	a.Session.SaveFlight()
	a.Mu.Unlock()
	l := store.FlightFiles(a.Dir, ".json")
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
	_, err := os.Stat(TrailPath(a.Dir, id))
	return map[string]any{"report": r, "trend": hist, "replay": err == nil}
}
