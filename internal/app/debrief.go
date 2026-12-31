package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	"ogma/internal/domain/traffic"
)

const maxFlights = 60

// flight returns the current session, or starts one.
func (a *App) flight() *analysis.Flight {
	now := time.Now()
	if a.fl == nil || now.Sub(a.fl.Last) > 40*time.Minute {
		a.saveFlight()
		a.fl = &analysis.Flight{ID: now.Format(store.FlightID), Faults: map[string]int{}, Lands: []string{}, Sim: a.cfg.Source == "sim"}
	}
	f := a.fl
	f.Last = now
	if f.Field = a.e.F.Name; !f.Sim && a.plane != "" {
		f.Plane = traffic.PlaneName(a.plane)
	}
	return f
}

func (a *App) note(who, text string, g *model.Grade) {
	f := a.flight()
	if len(f.Lines) < 2000 {
		f.Lines = append(f.Lines, analysis.FlightLine{Time: time.Now().Format("15:04:05"), Who: who, Text: text, Grade: g, Ph: a.legNow()})
	}
	if who == "moi" {
		a.wait = nil
	}
	f.Dirty = true
}

// graded stores the grade of the message the pilot just said.
func (a *App) graded(g model.Grade) {
	f := a.flight()
	for i := len(f.Lines) - 1; i >= 0 && i >= len(f.Lines)-3; i-- {
		if f.Lines[i].Who == "moi" && f.Lines[i].Grade == nil {
			f.Lines[i].Grade = &g
			break
		}
	}
	f.Said++
	f.Sum += g.Score
	a.leg.Sum, a.leg.N = a.leg.Sum+g.Score, a.leg.N+1
	f.Score = math.Round(float64(f.Sum)/float64(f.Said)*10) / 10
	for _, k := range g.Keys {
		f.Faults[k]++
	}
	if n := len(a.log); n > 0 && a.log[n-1].Who == "moi" {
		a.log[n-1].Score, a.log[n-1].Tips = g.Score, g.Tips
	}
	a.tips, a.tipsAt = g.Tips, time.Now()
	f.Dirty = true
}

// watchFlight records take-offs and landings.
func (a *App) watchFlight() {
	o := a.e.Tr.Own
	if o == nil {
		return
	}
	if a.fl == nil {
		return // the session starts with the first message
	}
	f := a.fl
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
	touch := f.Down && o.OnRunway(a.e.F)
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
		rwy := a.e.F.RwyA
		if math.Abs(geo.AngDiff(o.Trk, a.e.F.RwyHdg(rwy))) > 90 {
			rwy = a.e.F.RwyB
		}
		d, c := a.e.F.Rel(rwy, o.Pos)
		s := fmt.Sprintf("Atterrissage à %s, piste %s : %d kt, environ %d ft/min en courte finale, à %d m du seuil et %d m de l'axe", a.e.F.Name, rwy, int(o.GS), phrase.Round(v, 50), phrase.Round(math.Max(-d, 0), 50), int(math.Abs(c)))
		f.Lands = append(f.Lands, s)
		f.Touch = append(f.Touch, analysis.Touchdown{Vs: v, Far: math.Max(-d, 0)})
		a.note("vol", s+".", nil)
		a.logLanding(a.e.F.Name, v, c)
	} else if !o.Ground && o.GS > 40 {
		f.Vs = nil
		if d := o.Pos.Sub(a.e.F.Center()).Len(); d < 4000 {
			a.note("vol", "Décollage de "+a.e.F.Name+".", nil)
		}
	}
}

func (a *App) saveFlight() {
	f := a.fl
	if f != nil && a.recd.id == f.ID && a.e.Now().Sub(a.recd.flush) > recFlush {
		a.recSave()
	}
	if f == nil || f.Said == 0 {
		return
	}
	a.saveTrail(f)
	if !f.Dirty {
		return
	}
	if os.MkdirAll(store.FlightDir(a.dir), 0o755) != nil {
		return
	}
	b, _ := json.Marshal(f)
	f.Dirty = store.ReplaceFile(store.FlightPath(a.dir, f.ID, ".json"), b) != nil // tried again later
	l := store.FlightIDs(a.dir, ".json")
	if n := len(l) - maxFlights; n > 0 {
		for _, id := range store.FlightIDs(a.dir, "") { // also those with only a recording
			if id < l[n] && id != f.ID {
				store.DeleteFlight(a.dir, id)
			}
		}
	}
}

// flights summarises the sessions, most recent first; with id, a single complete one.
func (a *App) flights(id string) any {
	a.mu.Lock()
	a.saveFlight()
	a.mu.Unlock()
	out := []analysis.Flight{}
	for _, p := range slices.Backward(store.FlightFiles(a.dir, ".json")) {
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
	return map[string]any{"flights": out, "faults": coach.FaultNames, "any": store.HasFlights(a.dir)}
}

// clearFlights deletes every flight, even one with only a recording.
func (a *App) clearFlights() error {
	a.fl, a.wait, a.recd = nil, nil, recorder{}
	return cleared(store.ClearFlights(a.dir))
}

// cleared tells the player that something could not be deleted.
func cleared(err error) error {
	if err == nil {
		return nil
	}
	log.Print("delete: ", err)
	return errors.New("certains fichiers n'ont pas pu être effacés, réessaie plus tard")
}
