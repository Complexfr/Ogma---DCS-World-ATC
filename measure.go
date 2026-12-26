package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Bilan de la radio : mesures prises sur chaque message, compétences, points
// forts et faibles, et charge estimée par phase de vol. La charge mentale ne se
// mesure pas à la radio : c'est une estimation, dont le calcul est montré.

// voiceMeta décrit un message parlé.
type voiceMeta struct {
	at   time.Time // début de la voix
	dur  float64   // du premier au dernier mot, secondes
	gap  float64   // part de silence entre les mots, 0 à 1
	over bool      // touche appuyée pendant que l'ATC parlait
}

const minPause = 0.25 // secondes : en dessous, c'est l'articulation

// measureVoice cherche le début de la voix et les pauses. press est l'instant où
// l'enregistrement commence.
func measureVoice(pcm []float32, rate int, press time.Time) voiceMeta {
	m := voiceMeta{at: press}
	n := rate / 50
	if n == 0 || len(pcm) < n*5 {
		return m
	}
	l := make([]float64, len(pcm)/n)
	for i := range l {
		s := 0.0
		for _, v := range pcm[i*n : (i+1)*n] {
			s += float64(v) * float64(v)
		}
		l[i] = math.Sqrt(s / float64(n))
	}
	o := slices.Clone(l)
	sort.Float64s(o)
	// Entre le fond et la voix : un quart du chemin.
	low, high := o[len(o)/20], o[len(o)*19/20]
	if high < 1e-4 || high < 2*low {
		return m
	}
	lim := low + (high-low)*0.15
	first, last, run, pause := -1, -1, 0, 0
	for i, v := range l {
		if v < lim {
			run++
			continue
		}
		if first < 0 {
			first = i
		} else if float64(run)*0.02 >= minPause {
			pause += run
		}
		last, run = i, 0
	}
	m.at = press.Add(time.Duration(first) * 20 * time.Millisecond)
	m.dur = float64(last-first+1) * 0.02
	m.gap = float64(pause) * 0.02 / m.dur
	return m
}

// waiting est une consigne à répéter, encore sans réponse.
type waiting struct {
	at time.Time
	f  *Flight
	n  int // ligne de la consigne
}

const answerIn = 30 * time.Second

// spoke est appelé à la fin d'un message de l'ATC pour ce pilote (verrou tenu).
func (a *App) spoke(p *Pilot) {
	now := time.Now()
	if a.ends = append(a.ends, now); len(a.ends) > 6 {
		a.ends = a.ends[1:]
	}
	a.wait = nil
	if f := a.fl; f != nil && p.due(a.e.Now()) {
		for i := len(f.Lines) - 1; i >= 0; i-- {
			if f.Lines[i].Who == "atc" {
				a.wait = &waiting{now, f, i}
				break
			}
		}
	}
}

// voiced ajoute les mesures au message que le pilote vient de dire.
func (a *App) voiced(m voiceMeta) {
	f := a.fl
	if f == nil || len(f.Lines) == 0 || f.Lines[len(f.Lines)-1].Who != "moi" {
		return
	}
	x := &f.Lines[len(f.Lines)-1]
	x.Dur, x.Gap, x.Over = math.Round(m.dur*10)/10, math.Round(m.gap*100)/100, m.over
	for i := len(a.ends) - 1; i >= 0; i-- {
		if d := m.at.Sub(a.ends[i]); d >= 0 {
			if d < answerIn {
				x.React = max(0.1, math.Round(d.Seconds()*10)/10)
			}
			a.ends = a.ends[i+1:]
			break
		}
	}
}

// loadTick compte le temps de chaque phase et les consignes restées sans
// réponse, une fois par seconde (verrou tenu).
func (a *App) loadTick(now time.Time) {
	f := a.fl
	if f == nil {
		return
	}
	if w := a.wait; w != nil && !a.talking && now.Sub(w.at) > answerIn+5*time.Second {
		if a.wait = nil; w.f == f && w.n < len(f.Lines) {
			f.Lines[w.n].Mute, f.dirty = true, true
		}
	}
	if o := a.e.Tr.Own; o != nil && !a.paused && now.Sub(o.Seen) < 5*time.Second {
		if f.Time == nil {
			f.Time = map[string]int{}
		}
		ph := a.legNow()
		if f.Time[ph]++; f.Time[ph]%30 == 0 {
			f.dirty = true
		}
		a.trail(f, o)
	}
}

// legs sont les phases du bilan, dans l'ordre d'un vol.
var legs = []struct{ key, name, in, at string }{
	{"sol", "Sol", "on the ground", "au sol"},
	{"depart", "Départ", "on departure", "au départ"},
	{"route", "En route", "en route", "en route"},
	{"mission", "Mission", "on mission", "en mission"},
	{"approche", "Approche", "on approach", "en approche"},
	{"tour", "Tour de piste", "in the pattern", "en tour de piste"},
	{"finale", "Finale", "on final", "en finale"},
}

// legNow donne la phase de vol du moment, vide sans position.
func (a *App) legNow() string {
	e, o := a.e, a.e.Tr.Own
	if o == nil {
		return ""
	}
	p := e.Pilots["own"]
	if p == nil {
		p = &Pilot{}
	}
	if o.Ground {
		switch {
		case o.onRunway(e.F) && (p.Phase == phLineup || p.Phase == phTakeoff):
			return "depart"
		case o.onRunway(e.F) && o.GS > 40 && (p.Phase == phCleared || p.Phase == phRollout || p.Phase == phPattern):
			return "finale"
		}
		return "sol"
	}
	leg, best := "", math.Inf(1)
	for _, r := range []string{e.F.RwyA, e.F.RwyB} {
		if l, d := o.Leg(e.F, r); l != "" && d < best && (l != "final" || d < 5*nm) {
			leg, best = l, d
		}
	}
	far := o.Pos.Sub(e.F.Center()).Len()
	if e.sideLast != "" && e.Now().Sub(e.sideAt) < 90*time.Second {
		switch e.sideLast {
		case svcMarshal, svcBoatApp:
			return "approche"
		case svcBoat:
			if e.CV.Phase == cvBall {
				return "finale"
			}
			return "tour"
		case svcAwacs, svcJtac, svcRange:
			return "mission"
		}
	}
	out := p.Phase == phTakeoff || p.Phase == phDep
	switch {
	case out && leg != "downwind" && leg != "base" && far < 10*nm:
		return "depart"
	case leg == "final" && !out:
		return "finale"
	case leg != "" && !(p.Phase == phDep && far > 3*nm), p.Phase == phPattern || p.Phase == phCleared:
		return "tour"
	case p.Phase == phInbound || p.Svc == svcApproach && !out:
		return "approche"
	}
	return "route"
}

// ---- Analyse d'un vol ------------------------------------------------------

type skill struct {
	Key   string  `json:"key"`
	Name  string  `json:"name"`
	Score float64 `json:"score"` // sur 10
	Past  float64 `json:"past"`  // moyenne des vols précédents, -1 sans
	N     int     `json:"n"`     // messages comptés
	Why   string  `json:"why"`
}

type phaseLoad struct {
	Key   string  `json:"key"`
	Name  string  `json:"name"`
	Sec   int     `json:"sec"`
	Said  int     `json:"said"`
	Miss  int     `json:"miss"`  // messages à problème, consignes sans réponse comprises
	Mute  int     `json:"mute"`  // consignes sans réponse
	React float64 `json:"react"` // médiane, 0 sans mesure
	NR    int     `json:"nr"`
	Gap   float64 `json:"gap"`  // médiane
	Rate  float64 `json:"rate"` // messages par minute
	Load  int     `json:"load"` // 0 à 100, -1 sans assez de messages

	reacts, gaps []float64
	all          int
}

type radioPoint struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	Said  string `json:"said,omitempty"` // exemple du vol
	Tip   string `json:"tip,omitempty"`
}

type reaction struct {
	T    int     `json:"t"` // secondes depuis le premier message
	Time string  `json:"time"`
	V    float64 `json:"v"`
	Ph   string  `json:"ph"`
	Text string  `json:"text"`
}

type Report struct {
	React  float64      `json:"react"` // médiane
	NR     int          `json:"nr"`
	Mute   int          `json:"mute"`
	Again  int          `json:"again"`
	Over   int          `json:"over"`
	Skills []skill      `json:"skills"`
	Phases []phaseLoad  `json:"phases"`
	Good   []radioPoint `json:"good"`
	Bad    []radioPoint `json:"bad"`
	Reacts []reaction   `json:"reacts"`
}

// median, arrondie au centième.
func median(l []float64) float64 {
	if len(l) == 0 {
		return 0
	}
	l = slices.Clone(l)
	sort.Float64s(l)
	if n := len(l); n%2 == 0 {
		return math.Round((l[n/2-1]+l[n/2])*50) / 100
	}
	return l[len(l)/2]
}

// Repères du calcul, repris dans la page. Une réponse de pilote de ligne vient
// environ 3 s après la consigne (Cardosi, cité par une étude du DLR de 2025) ;
// les autres bornes sont des choix d'Ogma.
const (
	reactGood, reactBad = 3.0, 12.0
	gapGood, gapBad     = 0.10, 0.50
	missBad             = 0.50
	rateBad             = 6.0
)

func ramp(v, lo, hi float64) float64 { return math.Max(0, math.Min(1, (v-lo)/(hi-lo))) }

// estimate pondère les indices disponibles ; ceux qui manquent ne comptent pas.
func (p *phaseLoad) estimate() {
	p.Load = -1
	if p.Said < 2 {
		return
	}
	sum, w := 0.0, 0.0
	add := func(v, k float64) { sum, w = sum+v*k, w+k }
	if p.NR > 0 {
		add(ramp(p.React, reactGood, reactBad), 40)
	}
	add(ramp(float64(p.Miss)/float64(p.Said+p.Mute), 0, missBad), 30)
	if len(p.gaps) > 0 {
		add(ramp(p.Gap, gapGood, gapBad), 20)
	}
	if p.Sec >= 30 {
		add(ramp(p.Rate, 0, rateBad), 10)
	}
	p.Load = int(math.Round(sum / w * 100))
}

func daySec(s string) int {
	t, err := time.Parse("15:04:05", s)
	if err != nil {
		return 0
	}
	return t.Hour()*3600 + t.Minute()*60 + t.Second()
}

var skillNames = map[string][2]string{
	"collationnement": {"Collationnement", "Part des consignes répétées en entier."},
	"indicatif":       {"Indicatif", "Part des messages avec ton indicatif."},
	"incompris":       {"Clarté", "Part des messages compris du premier coup."},
	"mots":            {"Mots standard", "Part des messages sans mot familier."},
	"long":            {"Concision", "Part des messages de moins de 33 mots."},
	"station":         {"Premier appel", "Part des premiers appels qui nomment la station."},
	"vitesse":         {"Rapidité", "Temps entre la fin de la consigne et le début de ta réponse."},
	"fluide":          {"Fluidité", "Part de silence entre tes mots."},
}

var goodRadio = map[string]string{
	"collationnement": "Tu répètes les consignes en entier.",
	"indicatif":       "Ton indicatif est là presque à chaque message.",
	"incompris":       "Tes demandes sont claires.",
	"mots":            "Tu emploies les mots standard.",
	"long":            "Tes messages sont courts.",
	"station":         "Tu nommes la station au premier appel.",
	"vitesse":         "Tu réponds vite aux consignes.",
	"fluide":          "Tu parles sans hésiter.",
}

var badRadio = map[string]string{
	"collationnement": "Répète la piste, l'autorisation, le cap, l'altitude et le code.",
	"indicatif":       "Dis ton indicatif à chaque message : au début d'une demande, à la fin d'une répétition.",
	"incompris":       "Fais des phrases courtes : station, indicatif, demande.",
	"mots":            "Remplace les mots familiers par « affirm », « negative », « roger », « wilco » et « request ».",
	"long":            "Coupe tes longs messages en deux.",
	"station":         "Au premier appel, nomme la station avant ton indicatif.",
	"vitesse":         "Note la consigne pendant que l'ATC parle, puis réponds aussitôt. S'il te faut du temps : « standby ».",
	"fluide":          "Prépare ta phrase avant d'appuyer sur la touche.",
}

// Consignes sans mesure « echo », dans les vols d'avant la 0.27.0.
var reHes = regexp.MustCompile(`(?i)\b(um+|uh+|euh+|er)\b`)

// analyse tire le bilan des messages d'un vol.
func analyse(f *Flight) Report {
	r := Report{Skills: []skill{}, Phases: []phaseLoad{}, Good: []radioPoint{}, Bad: []radioPoint{}, Reacts: []reaction{}}
	by := map[string]*phaseLoad{}
	for _, l := range legs {
		by[l.key] = &phaseLoad{Key: l.key, Name: l.name, Sec: f.Time[l.key]}
	}
	said, echo, first, start := 0, 0, 0, -1
	faults := map[string]int{}
	worst := map[string]flightLine{}
	var reacts, gaps []float64
	for _, x := range f.Lines {
		t := daySec(x.Time)
		if start < 0 {
			start = t
		}
		if t < start {
			t += 86400 // minuit passé
		}
		p := by[x.Ph]
		if x.Who == "atc" || x.Who == "moi" {
			if p != nil {
				p.all++
			}
		}
		if x.Mute {
			if r.Mute++; p != nil {
				p.Mute, p.Miss = p.Mute+1, p.Miss+1
			}
		}
		if x.Who != "moi" || x.Grade == nil {
			continue
		}
		said++
		if x.Echo {
			echo++
		}
		if x.First {
			first++
		}
		if x.Again {
			r.Again++
		}
		if x.Over {
			r.Over++
		}
		bad := x.Again
		for _, k := range x.Keys {
			faults[k]++
			bad = bad || k == "collationnement" || k == "incompris"
			if w, ok := worst[k]; !ok || x.Score < w.Score {
				worst[k] = x
			}
		}
		if p != nil {
			if p.Said++; bad {
				p.Miss++
			}
		}
		if x.Echo && x.React > 0 {
			reacts = append(reacts, x.React)
			r.Reacts = append(r.Reacts, reaction{t - start, x.Time, x.React, x.Ph, x.Text})
			if p != nil {
				p.reacts = append(p.reacts, x.React)
			}
			if w, ok := worst["vitesse"]; !ok || x.React > w.React {
				worst["vitesse"] = x
			}
		}
		if x.Dur >= 1 {
			g := x.Gap
			if reHes.MatchString(x.Text) {
				g += 0.1
			}
			gaps = append(gaps, g)
			if p != nil {
				p.gaps = append(p.gaps, g)
			}
			if w, ok := worst["fluide"]; !ok || x.Gap > w.Gap {
				worst["fluide"] = x
			}
		}
	}
	r.React, r.NR = math.Round(median(reacts)*10)/10, len(reacts)

	add := func(k string, v float64, n int) {
		v = math.Round(math.Max(0, math.Min(10, v))*10) / 10
		r.Skills = append(r.Skills, skill{k, skillNames[k][0], v, -1, n, skillNames[k][1]})
	}
	part := func(k string, n, extra int) {
		add(k, 10*float64(n-faults[k])/float64(n+extra), n+extra)
	}
	if n := echo + r.Mute; n >= 2 {
		part("collationnement", echo, r.Mute)
	}
	if said >= 3 {
		for _, k := range []string{"indicatif", "incompris", "mots", "long"} {
			part(k, said, 0)
		}
	}
	if first >= 2 {
		part("station", first, 0)
	}
	if len(reacts) >= 2 {
		add("vitesse", 10*(1-ramp(r.React, reactGood, reactBad)), len(reacts))
	}
	if len(gaps) >= 3 {
		add("fluide", 10*(1-ramp(median(gaps), gapGood, gapBad)), len(gaps))
	}
	sort.SliceStable(r.Skills, func(i, j int) bool { return r.Skills[i].Score > r.Skills[j].Score })

	for _, l := range legs {
		p := by[l.key]
		if p.Said == 0 && p.Mute == 0 && p.Sec < 30 {
			continue
		}
		p.React, p.NR, p.Gap = math.Round(median(p.reacts)*10)/10, len(p.reacts), median(p.gaps)
		if p.Sec >= 30 {
			p.Rate = math.Round(float64(p.all)/float64(p.Sec)*600) / 10
		}
		p.estimate()
		r.Phases = append(r.Phases, *p)
	}

	for _, s := range r.Skills {
		if s.Score >= 8.5 && len(r.Good) < 3 {
			r.Good = append(r.Good, radioPoint{Title: s.Name, Text: goodRadio[s.Key]})
		}
	}
	for i := len(r.Skills) - 1; i >= 0 && len(r.Bad) < 3; i-- {
		if s := r.Skills[i]; s.Score < 8 {
			b := radioPoint{Title: s.Name, Text: badRadio[s.Key]}
			if w, ok := worst[s.Key]; ok {
				b.Said = w.Text
				switch s.Key {
				case "vitesse":
					b.Tip = "Ta réponse a commencé après " + comma(w.React) + " s."
				case "fluide":
					b.Tip = fmt.Sprintf("%.0f %% de silence entre les mots.", w.Gap*100)
				default:
					if i := slices.Index(w.Keys, s.Key); i >= 0 && i < len(w.Tips) {
						b.Tip = w.Tips[i]
					}
				}
			}
			r.Bad = append(r.Bad, b)
		}
	}
	if s := r.slowest(); s != nil {
		r.Bad = append(r.Bad, radioPoint{Title: "Réactions plus lentes " + legAt(s.Key), Text: fmt.Sprintf("Ta réponse y vient en %s s, contre %s s sur tout le vol. C'est souvent la phase où le pilotage prend le plus d'attention : prépare tes messages avant d'y entrer.", comma(s.React), comma(r.React))})
	}
	return r
}

func comma(v float64) string { return strings.ReplaceAll(fmt.Sprintf("%.1f", v), ".", ",") }

func legAt(k string) string {
	for _, l := range legs {
		if l.key == k {
			return l.at
		}
	}
	return ""
}

// slowest est la phase où les réponses viennent nettement plus tard.
func (r *Report) slowest() *phaseLoad {
	var b *phaseLoad
	for i := range r.Phases {
		if p := &r.Phases[i]; p.NR >= 2 && p.NR < r.NR && p.React > 1.4*r.React && p.React > reactGood+1 && (b == nil || p.React > b.React) {
			b = p
		}
	}
	return b
}

// heaviest est la phase à la charge estimée la plus forte.
func (r *Report) heaviest() *phaseLoad {
	var b *phaseLoad
	for i := range r.Phases {
		if p := &r.Phases[i]; p.Load >= 0 && (b == nil || p.Load > b.Load) {
			b = p
		}
	}
	return b
}

type trend struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
	React float64 `json:"react"`
	Load  int     `json:"load"`
}

func readFlight(p string) *Flight {
	var f Flight
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, &f) != nil {
		return nil
	}
	return &f
}

// report donne le bilan d'un vol, comparé aux précédents.
func (a *App) report(id string) any {
	a.mu.Lock()
	a.saveFlight()
	a.mu.Unlock()
	l, _ := filepath.Glob(filepath.Join(flightDir(a.dir), "*.json"))
	sort.Strings(l)
	i := slices.IndexFunc(l, func(p string) bool { return strings.TrimSuffix(filepath.Base(p), ".json") == id })
	if i < 0 {
		return map[string]string{"error": "Vol introuvable."}
	}
	f := readFlight(l[i])
	if f == nil {
		return map[string]string{"error": "Ce vol est illisible."}
	}
	r := analyse(f)
	hist, past, seen := []trend{}, map[string][]float64{}, 0
	point := func(f *Flight, r *Report) trend {
		t := trend{f.ID, f.Score, r.React, -1}
		if h := r.heaviest(); h != nil {
			t.Load = h.Load
		}
		return t
	}
	for j := i - 1; j >= 0 && len(hist) < 11; j-- {
		o := readFlight(l[j])
		if o == nil || o.Said < 3 {
			continue
		}
		q := analyse(o)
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
