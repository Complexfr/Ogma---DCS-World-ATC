// Package logs keeps the flights: exchanges, grades, recordings, logbook and reported faults.
package logs

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc/coach"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

// Graded stores the grade of the message the pilot just said.
func (a *Reviews) Graded(g model.Grade) {
	f := a.Session.Flight()
	for i := len(f.Lines) - 1; i >= 0 && i >= len(f.Lines)-3; i-- {
		if f.Lines[i].Who == "moi" && f.Lines[i].Grade == nil {
			f.Lines[i].Grade = &g
			break
		}
	}
	f.Said++
	f.Sum += g.Score
	a.Logbooks.Leg.Sum, a.Logbooks.Leg.N = a.Logbooks.Leg.Sum+g.Score, a.Logbooks.Leg.N+1
	f.Score = math.Round(float64(f.Sum)/float64(f.Said)*10) / 10
	for _, k := range g.Keys {
		f.Faults[k]++
	}
	if n := len(a.Log); n > 0 && a.Log[n-1].Who == "moi" {
		a.Log[n-1].Score, a.Log[n-1].Tips = g.Score, g.Tips
	}
	a.tips, a.tipsAt = g.Tips, time.Now()
	f.Dirty = true
}

// WatchFlight records take-offs and landings.
func (a *Reviews) WatchFlight() {
	o := a.E.Tr.Own
	if o == nil {
		return
	}
	if a.Session.Fl == nil {
		return // the session starts with the first message
	}
	f := a.Session.Fl
	if !f.Known {
		f.Known, f.Ground = true, o.Ground
		return
	}
	if !o.Ground {
		f.Vs = append(f.Vs, o.VS)
		if len(f.Vs) > 4 {
			f.Vs = f.Vs[1:]
		}
	}
	// A few feet above the ground, just before the threshold, DCS already reports the
	// aircraft on the ground: the touchdown is graded as soon as it is on the runway.
	if !o.Ground {
		f.Down = false
	} else if !f.Ground {
		f.Down = true
	}
	touch := f.Down && o.OnRunway(a.E.F)
	if o.Ground == f.Ground && !touch {
		return
	}
	f.Ground = o.Ground
	if touch && len(f.Vs) > 1 && o.GS > 40 {
		f.Down = false
		v := f.Vs[0] // the measurement covers 2.5 s: the oldest one precedes the touchdown
		for _, x := range f.Vs {
			v = min(v, x)
		}
		rwy := a.E.F.RwyA
		if math.Abs(geo.AngDiff(o.Trk, a.E.F.RwyHdg(rwy))) > 90 {
			rwy = a.E.F.RwyB
		}
		d, c := a.E.F.Rel(rwy, o.Pos)
		s := fmt.Sprintf("Atterrissage à %s, piste %s : %d kt, environ %d ft/min en courte finale, à %d m du seuil et %d m de l'axe", a.E.F.Name, rwy, int(o.GS), phrase.Round(v, 50), phrase.Round(math.Max(-d, 0), 50), int(math.Abs(c)))
		f.Lands = append(f.Lands, s)
		f.Touch = append(f.Touch, analysis.Touchdown{Vs: v, Far: math.Max(-d, 0)})
		a.Session.Note("vol", s+".", nil)
		a.Logbooks.LogLanding(a.E.F.Name, v, c)
	} else if !o.Ground && o.GS > 40 {
		f.Vs = nil
		if d := o.Pos.Sub(a.E.F.Center()).Len(); d < 4000 {
			a.Session.Note("vol", "Décollage de "+a.E.F.Name+".", nil)
		}
	}
}

// Flights summarises the sessions, most recent first; with id, a single complete one.
func (a *Reviews) Flights(id string) any {
	a.Mu.Lock()
	a.Session.SaveFlight()
	a.Mu.Unlock()
	out := []analysis.Flight{}
	for _, p := range slices.Backward(store.FlightFiles(a.Dir, ".json")) {
		name := strings.TrimSuffix(filepath.Base(p), ".json")
		if id != "" && name != id {
			continue
		}
		var f analysis.Flight
		b, err := os.ReadFile(p)
		if err != nil || json.Unmarshal(b, &f) != nil {
			continue
		}
		if id == "" {
			f.Lines = nil
		}
		out = append(out, f)
	}
	return map[string]any{"flights": out, "faults": coach.FaultNames, "any": store.HasFlights(a.Dir)}
}

// ClearFlights deletes every flight, even one with only a recording.
func (a *Reviews) ClearFlights() error {
	a.Session.Fl, a.Session.Wait, a.Session.Recd = nil, nil, recorder{}
	return Cleared(store.ClearFlights(a.Dir))
}
