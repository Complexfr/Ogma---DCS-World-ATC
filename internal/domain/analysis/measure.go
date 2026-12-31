// Package analysis reviews flights: phraseology, landings, logbook.
package analysis

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Radio review: measurements taken on each message, skills, strengths and
// weaknesses, and estimated workload per flight phase. Mental workload cannot be
// measured over the radio: this is an estimate, and its calculation is shown.

// VoiceMeta describes a spoken message.
type VoiceMeta struct {
	At   time.Time // start of the voice
	Dur  float64   // from the first to the last word, seconds
	Gap  float64   // share of silence between words, 0 to 1
	Over bool      // key pressed while ATC was talking
}

const minPause = 0.25 // seconds: below this, it is articulation

// MeasureVoice finds the start of the voice and the pauses. press is the moment
// recording starts.
func MeasureVoice(pcm []float32, rate int, press time.Time) VoiceMeta {
	m := VoiceMeta{At: press}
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
	// Between the background and the voice: a quarter of the way.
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
	m.At = press.Add(time.Duration(first) * 20 * time.Millisecond)
	m.Dur = float64(last-first+1) * 0.02
	m.Gap = float64(pause) * 0.02 / m.Dur
	return m
}

// Waiting is an instruction to read back, still unanswered.
type Waiting struct {
	At time.Time
	F  *Flight
	N  int // line of the instruction
}

const AnswerIn = 30 * time.Second

// Legs are the phases of the review, in flight order.
var Legs = []struct{ Key, name, In, At string }{
	{"sol", "Sol", "on the ground", "au sol"},
	{"depart", "Départ", "on departure", "au départ"},
	{"route", "En route", "en route", "en route"},
	{"mission", "Mission", "on mission", "en mission"},
	{"approche", "Approche", "on approach", "en approche"},
	{"tour", "Tour de piste", "in the pattern", "en tour de piste"},
	{"finale", "Finale", "on final", "en finale"},
}

// ---- Flight analysis -------------------------------------------------------

type skill struct {
	Key   string  `json:"key"`
	Name  string  `json:"name"`
	Score float64 `json:"score"` // out of 10
	Past  float64 `json:"past"`  // average of previous flights, -1 if none
	N     int     `json:"n"`     // messages counted
	Why   string  `json:"why"`
}

type phaseLoad struct {
	Key   string  `json:"key"`
	Name  string  `json:"name"`
	Sec   int     `json:"sec"`
	Said  int     `json:"said"`
	Miss  int     `json:"miss"`  // problem messages, including unanswered instructions
	Mute  int     `json:"mute"`  // unanswered instructions
	React float64 `json:"react"` // median, 0 if not measured
	NR    int     `json:"nr"`
	Gap   float64 `json:"gap"`  // median
	Rate  float64 `json:"rate"` // messages per minute
	Load  int     `json:"load"` // 0 to 100, -1 without enough messages

	reacts, gaps []float64
	all          int
}

type radioPoint struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	Said  string `json:"said,omitempty"` // example from the flight
	Tip   string `json:"tip,omitempty"`
}

type reaction struct {
	T    int     `json:"t"` // seconds since the first message
	Time string  `json:"time"`
	V    float64 `json:"v"`
	Ph   string  `json:"ph"`
	Text string  `json:"text"`
}

type Report struct {
	React  float64      `json:"react"` // median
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

// median, rounded to the hundredth.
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

// Reference points of the calculation, repeated on the page. An airline pilot's
// reply comes about 3 s after the instruction (Cardosi, cited by a 2025 DLR
// study); the other bounds are Ogma's own choices.
const (
	reactGood, reactBad = 3.0, 12.0
	gapGood, gapBad     = 0.10, 0.50
	missBad             = 0.50
	rateBad             = 6.0
)

func ramp(v, lo, hi float64) float64 { return math.Max(0, math.Min(1, (v-lo)/(hi-lo))) }

// estimate weights the available indicators; missing ones do not count.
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

// Instructions without an "echo" measurement, in flights from before 0.27.0.
var reHes = regexp.MustCompile(`(?i)\b(um+|uh+|euh+|er)\b`)

// Analyse builds the review from a flight's messages.
func Analyse(f *Flight) Report {
	r := Report{Skills: []skill{}, Phases: []phaseLoad{}, Good: []radioPoint{}, Bad: []radioPoint{}, Reacts: []reaction{}}
	by := map[string]*phaseLoad{}
	for _, l := range Legs {
		by[l.Key] = &phaseLoad{Key: l.Key, Name: l.name, Sec: f.Time[l.Key]}
	}
	said, echo, first, start := 0, 0, 0, -1
	faults := map[string]int{}
	worst := map[string]FlightLine{}
	var reacts, gaps []float64
	for _, x := range f.Lines {
		t := daySec(x.Time)
		if start < 0 {
			start = t
		}
		if t < start {
			t += 86400 // past midnight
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

	for _, l := range Legs {
		p := by[l.Key]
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
	if s := r.Slowest(); s != nil {
		r.Bad = append(r.Bad, radioPoint{Title: "Réactions plus lentes " + legAt(s.Key), Text: fmt.Sprintf("Ta réponse y vient en %s s, contre %s s sur tout le vol. C'est souvent la phase où le pilotage prend le plus d'attention : prépare tes messages avant d'y entrer.", comma(s.React), comma(r.React))})
	}
	return r
}

func comma(v float64) string { return strings.ReplaceAll(fmt.Sprintf("%.1f", v), ".", ",") }

func legAt(k string) string {
	for _, l := range Legs {
		if l.Key == k {
			return l.At
		}
	}
	return ""
}

// Slowest is the phase where replies come clearly later.
func (r *Report) Slowest() *phaseLoad {
	var b *phaseLoad
	for i := range r.Phases {
		if p := &r.Phases[i]; p.NR >= 2 && p.NR < r.NR && p.React > 1.4*r.React && p.React > reactGood+1 && (b == nil || p.React > b.React) {
			b = p
		}
	}
	return b
}

// Heaviest is the phase with the highest estimated workload.
func (r *Report) Heaviest() *phaseLoad {
	var b *phaseLoad
	for i := range r.Phases {
		if p := &r.Phases[i]; p.Load >= 0 && (b == nil || p.Load > b.Load) {
			b = p
		}
	}
	return b
}

type Trend struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
	React float64 `json:"react"`
	Load  int     `json:"load"`
}
