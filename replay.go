package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Rejeu : la trajectoire de chaque séance, gardée à côté de sa transcription.

const (
	trailEvery = 2 * time.Second
	trailMax   = 9000 // cinq heures
	mateEvery  = 5 * time.Second
	mateMax    = 16
	mateRange  = 40 * nm
)

// Trail est la trajectoire d'une séance. Chaque point : secondes depuis T0,
// latitude, longitude, pieds, nœuds, route.
type Trail struct {
	Map string                `json:"map"`
	T0  string                `json:"t0"` // heure de l'horloge du PC
	Own [][6]float64          `json:"own"`
	Oth map[string]*trailMate `json:"oth"`

	at, mate time.Time
	saved    int // points déjà écrits
	t0       time.Time
}

type trailMate struct {
	Type string       `json:"type"`
	P    [][4]float64 `json:"p"` // secondes, latitude, longitude, pieds
}

func round5(v float64) float64 { return math.Round(v*1e5) / 1e5 }

// trail enregistre la position, appelée chaque seconde pendant une séance
// (verrou tenu).
func (a *App) trail(f *Flight, o *Track) {
	now := time.Now()
	r := f.trail
	if r == nil {
		r = &Trail{Map: a.e.F.Map, T0: now.Format("15:04:05"), t0: now, Oth: map[string]*trailMate{}}
		f.trail = r
	}
	if r.Map != a.e.F.Map || now.Sub(r.at) < trailEvery || len(r.Own) >= trailMax {
		return
	}
	// À l'arrêt, un point toutes les 20 secondes suffit.
	if o.Ground && o.GS < 2 && now.Sub(r.at) < 20*time.Second {
		return
	}
	r.at = now
	s := math.Round(now.Sub(r.t0).Seconds())
	lat, lon := a.e.F.Geo(o.Pos)
	r.Own = append(r.Own, [6]float64{s, round5(lat), round5(lon), math.Round(o.AltFt), math.Round(o.GS), math.Round(o.Trk)})
	if now.Sub(r.mate) < mateEvery {
		return
	}
	r.mate = now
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
			m = &trailMate{Type: planeName(t.Type)}
			r.Oth[t.ID] = m
		}
		if len(m.P) < trailMax/2 {
			lat, lon := a.e.F.Geo(t.Pos)
			m.P = append(m.P, [4]float64{s, round5(lat), round5(lon), math.Round(t.AltFt)})
		}
		n++
	}
}

func trailPath(dir, id string) string { return filepath.Join(flightDir(dir), id+".trajet") }

func (a *App) saveTrail(f *Flight) {
	if f.trail == nil || len(f.trail.Own) < 5 || len(f.trail.Own) < f.trail.saved+f.trail.saved/50+1 || os.MkdirAll(flightDir(a.dir), 0o755) != nil {
		return
	}
	f.trail.saved = len(f.trail.Own)
	if b, err := json.Marshal(f.trail); err == nil {
		replaceFile(trailPath(a.dir, f.ID), b)
	}
}

// replay prépare le rejeu : tout en milles autour du premier point.
func (a *App) replay(id string) map[string]any {
	a.mu.Lock()
	a.saveFlight()
	a.mu.Unlock()
	none := map[string]any{"error": "Aucune trajectoire gardée pour ce vol."}
	if id != filepath.Base(id) || strings.ContainsAny(id, `/\`) {
		return none
	}
	var r Trail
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
		return math.Round(v.X/nm*1000) / 1000, math.Round(v.Y/nm*1000) / 1000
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
	for _, x := range fields {
		if x.Map != r.Map {
			continue
		}
		for _, s := range x.Strips {
			d := dirVec(s.Course).Mul(s.Length)
			ax, ay := xy(s.Lat, s.Lon)
			bx, by := xy(s.Geo(d))
			if math.Hypot(ax, ay) < 400 {
				fl = append(fl, map[string]any{"name": x.Name, "a": [2]float64{ax, ay}, "b": [2]float64{bx, by}})
			}
		}
	}
	return map[string]any{"t0": r.T0, "own": own, "oth": oth, "fields": fl}
}

// nearestOn cherche le terrain le plus proche sur un théâtre.
func nearestOn(m string, lat, lon float64) (*Airfield, float64) {
	var b *Airfield
	bd := math.Inf(1)
	for _, f := range fields {
		if f.Map == m {
			if d := f.Local(lat, lon).Len(); d < bd {
				b, bd = f, d
			}
		}
	}
	return b, bd
}
