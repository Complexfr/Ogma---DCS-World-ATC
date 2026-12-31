package app

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Replay: the trajectory of each session, kept next to its transcript.

const (
	trailEvery = 2 * time.Second
	trailMax   = 9000 // five hours
	mateEvery  = 5 * time.Second
	mateMax    = 16
	mateRange  = 40 * geo.Nm
)

func round5(v float64) float64 { return math.Round(v*1e5) / 1e5 }

// trail records the position, called every second during a session (lock held).
func (a *App) trail(f *analysis.Flight, o *traffic.Track) {
	now := time.Now()
	r := f.Trail
	if r == nil {
		r = &analysis.Trail{Map: a.e.F.Map, T0: now.Format("15:04:05"), Start: now, Oth: map[string]*analysis.TrailMate{}}
		f.Trail = r
	}
	if r.Map != a.e.F.Map || now.Sub(r.At) < trailEvery || len(r.Own) >= trailMax {
		return
	}
	// When stopped, one point every 20 seconds is enough.
	if o.Ground && o.GS < 2 && now.Sub(r.At) < 20*time.Second {
		return
	}
	r.At = now
	s := math.Round(now.Sub(r.Start).Seconds())
	lat, lon := a.e.F.Geo(o.Pos)
	r.Own = append(r.Own, [6]float64{s, round5(lat), round5(lon), math.Round(o.AltFt), math.Round(o.GS), math.Round(o.Trk)})
	if now.Sub(r.Mate) < mateEvery {
		return
	}
	r.Mate = now
	n := 0
	for _, t := range a.e.Tr.List() {
		if t.Pos.Sub(o.Pos).Len() > mateRange || t.Ground && t.GS < 2 || n >= mateMax {
			continue
		}
		m := r.Oth[t.ID]
		if m == nil {
			if len(r.Oth) >= 200 {
				continue
			}
			m = &analysis.TrailMate{Type: traffic.PlaneName(t.Type)}
			r.Oth[t.ID] = m
		}
		if len(m.P) < trailMax/2 {
			lat, lon := a.e.F.Geo(t.Pos)
			m.P = append(m.P, [4]float64{s, round5(lat), round5(lon), math.Round(t.AltFt)})
		}
		n++
	}
}

func trailPath(dir, id string) string { return store.FlightPath(dir, id, ".trail") }

func (a *App) saveTrail(f *analysis.Flight) {
	if f.Trail == nil || len(f.Trail.Own) < 5 || len(f.Trail.Own) < f.Trail.Saved+f.Trail.Saved/50+1 || os.MkdirAll(store.FlightDir(a.dir), 0o755) != nil {
		return
	}
	if b, err := json.Marshal(f.Trail); err == nil && store.ReplaceFile(trailPath(a.dir, f.ID), b) == nil {
		f.Trail.Saved = len(f.Trail.Own)
	}
}

// replay prepares the replay: everything in miles around the first point.
func (a *App) replay(id string) map[string]any {
	a.mu.Lock()
	a.saveFlight()
	a.mu.Unlock()
	none := map[string]any{"error": "Aucune trajectoire gardée pour ce vol."}
	if id != filepath.Base(id) || strings.ContainsAny(id, `/\`) {
		return none
	}
	var r analysis.Trail
	b, err := os.ReadFile(trailPath(a.dir, id))
	if err != nil || json.Unmarshal(b, &r) != nil || len(r.Own) == 0 {
		return none
	}
	f, _ := nearestOn(r.Map, r.Own[0][1], r.Own[0][2])
	if f == nil {
		return none
	}
	xy := func(lat, lon float64) (float64, float64) {
		v := f.Local(lat, lon)
		return math.Round(v.X/geo.Nm*1000) / 1000, math.Round(v.Y/geo.Nm*1000) / 1000
	}
	own := make([][6]float64, len(r.Own))
	for i, p := range r.Own {
		x, y := xy(p[1], p[2])
		own[i] = [6]float64{p[0], x, y, p[3], p[4], p[5]}
	}
	oth := []map[string]any{}
	for _, m := range r.Oth {
		if m == nil || len(m.P) < 2 {
			continue
		}
		l := make([][4]float64, len(m.P))
		for i, p := range m.P {
			x, y := xy(p[1], p[2])
			l[i] = [4]float64{p[0], x, y, p[3]}
		}
		oth = append(oth, map[string]any{"type": m.Type, "p": l})
	}
	fl := []map[string]any{}
	for _, x := range geo.Fields {
		if x.Map != r.Map {
			continue
		}
		for _, s := range x.Strips {
			d := geo.DirVec(s.Course).Mul(s.Length)
			ax, ay := xy(s.Lat, s.Lon)
			bx, by := xy(s.Geo(d))
			if math.Hypot(ax, ay) < 400 {
				fl = append(fl, map[string]any{"name": x.Name, "a": [2]float64{ax, ay}, "b": [2]float64{bx, by}})
			}
		}
	}
	return map[string]any{"t0": r.T0, "own": own, "oth": oth, "fields": fl}
}

// nearestOn finds the nearest airfield on a theatre.
func nearestOn(m string, lat, lon float64) (*geo.Airfield, float64) {
	var b *geo.Airfield
	bd := math.Inf(1)
	for _, f := range geo.Fields {
		if f.Map == m {
			if d := f.Local(lat, lon).Len(); d < bd {
				b, bd = f, d
			}
		}
	}
	return b, bd
}
