package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Débriefing : chaque séance est gardée sur ce PC, avec la note de chaque
// message, les évènements du vol et le bilan.

type flightLine struct {
	Time string `json:"time"`
	Who  string `json:"who"` // "moi", "atc" ou "vol"
	Text string `json:"text"`
	*Grade
	Ph    string  `json:"ph,omitempty"`    // phase de vol
	React float64 `json:"react,omitempty"` // délai après la fin du message de l'ATC, secondes
	Dur   float64 `json:"dur,omitempty"`   // durée de la voix
	Gap   float64 `json:"gap,omitempty"`   // part de silence entre les mots
	Over  bool    `json:"over,omitempty"`  // dit pendant que l'ATC parlait
	Mute  bool    `json:"mute,omitempty"`  // consigne restée sans réponse
}

type Flight struct {
	ID     string         `json:"id"` // date et heure de début
	Plane  string         `json:"plane"`
	Field  string         `json:"field"`
	Sim    bool           `json:"sim"`
	Lines  []flightLine   `json:"lines,omitempty"`
	Said   int            `json:"said"`
	Score  float64        `json:"score"` // moyenne sur 10
	Faults map[string]int `json:"faults"`
	Lands  []string       `json:"lands"`
	Time   map[string]int `json:"phases,omitempty"` // secondes par phase
	Coach  []string       `json:"coach,omitempty"`  // bilan de l'instructeur

	sum    int
	last   time.Time
	ground bool
	down   bool      // toucher pas encore noté
	vs     []float64 // dernières vitesses verticales en vol
	dirty  bool
	known  bool
	touch  []touchdown
	trail  *Trail
}

type touchdown struct{ vs, far float64 }

const maxFlights = 60

func flightDir(dir string) string { return filepath.Join(dir, "vols") }

// flight renvoie la séance en cours, ou en commence une.
func (a *App) flight() *Flight {
	now := time.Now()
	if a.fl == nil || now.Sub(a.fl.last) > 40*time.Minute {
		a.saveFlight()
		a.fl = &Flight{ID: now.Format("2006-01-02 15-04-05"), Faults: map[string]int{}, Lands: []string{}, Sim: a.cfg.Source == "sim"}
	}
	f := a.fl
	f.last = now
	if f.Field = a.e.F.Name; !f.Sim && a.plane != "" {
		f.Plane = planeName(a.plane)
	}
	return f
}

func (a *App) note(who, text string, g *Grade) {
	f := a.flight()
	if len(f.Lines) < 2000 {
		f.Lines = append(f.Lines, flightLine{Time: time.Now().Format("15:04:05"), Who: who, Text: text, Grade: g, Ph: a.legNow()})
	}
	if who == "moi" {
		a.wait = nil
	}
	f.dirty = true
}

// graded range la note du message que le pilote vient de dire.
func (a *App) graded(g Grade) {
	f := a.flight()
	for i := len(f.Lines) - 1; i >= 0 && i >= len(f.Lines)-3; i-- {
		if f.Lines[i].Who == "moi" && f.Lines[i].Grade == nil {
			f.Lines[i].Grade = &g
			break
		}
	}
	f.Said++
	f.sum += g.Score
	a.leg.sum, a.leg.n = a.leg.sum+g.Score, a.leg.n+1
	f.Score = math.Round(float64(f.sum)/float64(f.Said)*10) / 10
	for _, k := range g.Keys {
		f.Faults[k]++
	}
	if n := len(a.log); n > 0 && a.log[n-1].Who == "moi" {
		a.log[n-1].Score, a.log[n-1].Tips = g.Score, g.Tips
	}
	a.tips, a.tipsAt = g.Tips, time.Now()
	f.dirty = true
}

// watchFlight note les décollages et les atterrissages.
func (a *App) watchFlight() {
	o := a.e.Tr.Own
	if o == nil {
		return
	}
	if a.fl == nil {
		return // la séance commence au premier message
	}
	f := a.fl
	if !f.known {
		f.known, f.ground = true, o.Ground
		return
	}
	if !o.Ground {
		f.vs = append(f.vs, o.VS)
		if len(f.vs) > 4 {
			f.vs = f.vs[1:]
		}
	}
	// À quelques pieds du sol, juste avant le seuil, DCS donne déjà l'avion au sol :
	// le toucher se note dès qu'il est sur la piste.
	if !o.Ground {
		f.down = false
	} else if !f.ground {
		f.down = true
	}
	touch := f.down && o.onRunway(a.e.F)
	if o.Ground == f.ground && !touch {
		return
	}
	f.ground = o.Ground
	if touch && len(f.vs) > 1 && o.GS > 40 {
		f.down = false
		v := f.vs[0] // la mesure couvre 2,5 s : la plus ancienne précède le toucher
		for _, x := range f.vs {
			v = min(v, x)
		}
		rwy := a.e.F.RwyA
		if math.Abs(angDiff(o.Trk, a.e.F.RwyHdg(rwy))) > 90 {
			rwy = a.e.F.RwyB
		}
		d, c := a.e.F.Rel(rwy, o.Pos)
		s := fmt.Sprintf("Atterrissage à %s, piste %s : %d kt, environ %d ft/min en courte finale, à %d m du seuil et %d m de l'axe", a.e.F.Name, rwy, int(o.GS), round(v, 50), round(math.Max(-d, 0), 50), int(math.Abs(c)))
		f.Lands = append(f.Lands, s)
		f.touch = append(f.touch, touchdown{v, math.Max(-d, 0)})
		a.note("vol", s+".", nil)
		a.logLanding(a.e.F.Name, v, c)
	} else if !o.Ground && o.GS > 40 {
		f.vs = nil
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
	if !f.dirty {
		return
	}
	f.dirty = false
	d := flightDir(a.dir)
	if os.MkdirAll(d, 0o755) != nil {
		return
	}
	b, _ := json.Marshal(f)
	replaceFile(filepath.Join(d, f.ID+".json"), b)
	l, _ := filepath.Glob(filepath.Join(d, "*.json"))
	sort.Strings(l)
	for len(l) > maxFlights {
		removeFlight(strings.TrimSuffix(l[0], ".json"))
		l = l[1:]
	}
}

// flights résume les séances, la plus récente d'abord ; avec id, une seule complète.
func (a *App) flights(id string) any {
	a.mu.Lock()
	a.saveFlight()
	a.mu.Unlock()
	l, _ := filepath.Glob(filepath.Join(flightDir(a.dir), "*.json"))
	sort.Sort(sort.Reverse(sort.StringSlice(l)))
	out := []Flight{}
	for _, p := range l {
		name := strings.TrimSuffix(filepath.Base(p), ".json")
		if id != "" && name != id {
			continue
		}
		var f Flight
		b, err := os.ReadFile(p)
		if err != nil || json.Unmarshal(b, &f) != nil {
			continue
		}
		if id == "" {
			f.Lines = nil
		}
		out = append(out, f)
	}
	return map[string]any{"flights": out, "faults": faultNames}
}

func (a *App) clearFlights() {
	a.fl, a.wait, a.recd = nil, nil, recorder{}
	l, _ := filepath.Glob(filepath.Join(flightDir(a.dir), "*.json"))
	for _, p := range l {
		removeFlight(strings.TrimSuffix(p, ".json"))
	}
}
