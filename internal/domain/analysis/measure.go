// Package analysis reviews flights: phraseology, landings, logbook.
package analysis

import (
	"fmt"
	"math"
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

func comma(v float64) string { return strings.ReplaceAll(fmt.Sprintf("%.1f", v), ".", ",") }

func legAt(k string) string {
	for _, l := range Legs {
		if l.Key == k {
			return l.At
		}
	}
	return ""
}

type Trend struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
	React float64 `json:"react"`
	Load  int     `json:"load"`
}
