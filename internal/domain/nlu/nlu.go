// Package nlu understands what the pilot says.
package nlu

import (
	"math"
	"strconv"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

// Understanding: we look for the intent, not an exact phrase. 1. normalisation
// (numbers, homophones, recognition errors); 2. weighted patterns; 3. similarity
// to typical phrases; 4. the flight situation, provided by the engine, breaks
// ties.

type Parsed struct {
	Local     string // named local departure or return
	LocalRec  bool
	LocalSaid string // words that name it
	Repaired  string // phrase re-read by sound, otherwise empty
	Intent    string
	Score     float64
	Alt       string // second most likely intent
	AltScore  float64
	Runway    string // last runway mentioned
	Kind      string // "tg", "low", "stop" or ""
	Circuits  bool
	Dist      float64 // miles, 0 if absent
	Dir       string
	Point     string        // key of the reporting point mentioned
	Station   *geo.Airfield // airfield called at the start of the message
	Request   bool
	Pan       bool   // the message is also a pan pan
	Svc       string // position called: ground, tower or approach
	Callsign  string // callsign used, among the accepted ones
	Norm      string
	Learned   bool // understood thanks to a learned phrase
	Guess     bool // question asked because of the phase, not the words
	Aided     bool // only a plain yes of the pilot carries it out: proposed by a language model, or learned from one answer only
	Plain     bool // nothing is left to confirm: the pilot has said yes, or the words do not matter
	Asked     int  // number of the message of ATC that asks to confirm it
}

// Parse understands a phrase; if the text alone is not enough, it is re-read by
// sound, using radio expressions.
func Parse(text, callsign string, prior map[string]float64, f *geo.Airfield) Parsed {
	q := ParseText(text, callsign, prior, f)
	if q.Score >= config.Hearing.Sure {
		return q
	}
	if in, sure := Learned.Find("", q.Norm); in != "" && prior["~"+in] > -1 {
		s := config.Hearing.Sure - 0.02
		if sure && prior["~"+in] >= 0 {
			s = 0.9 // learned and expected in this phase
		}
		q.Alt, q.AltScore = q.Intent, q.Score
		q.Intent, q.Score, q.Learned, q.Aided = in, s, true, !sure
		return q
	}
	words := strings.Fields(strings.ReplaceAll(reClean.ReplaceAllString(phrase.ReDot.ReplaceAllString(strings.ToLower(text), " $1"), " "), "'", ""))
	fixed, gap := repair(words, prior, namesFor(callsign, f))
	if fixed == "" {
		return q
	}
	r := ParseText(fixed, callsign, prior, f)
	r.Score *= 1 - 1.1*gap
	r.AltScore *= 1 - 1.1*gap
	if r.Score <= q.Score+0.05 {
		return q
	}
	if gap > 0.1 && prior["~"+r.Intent] <= 0 || gap > 0.22 || reDenies.MatchString(q.Norm) && !reDenies.MatchString(r.Norm) {
		r.Score = math.Min(r.Score, config.Hearing.Sure-0.01) // plausible: needs confirming
	}
	r.Repaired = fixed
	return r
}

func ParseText(text, callsign string, prior map[string]float64, f *geo.Airfield) Parsed {
	p := Parsed{}
	n := Normalize(text, callsign, f, &p)
	p.Norm = n
	readValues(&p, n, f)
	n = reFuture.ReplaceAllString(n, "will report")
	n = reDescent.ReplaceAllString(n, "descending $1 $2")
	score := intentScores(&p, n)
	rank(&p, score, prior)
	arrange(&p, n, score)
	if name, rec, ok := LocalAsk(f, n); ok {
		p.Local, p.LocalRec, p.LocalSaid = name, rec, localWords(f, n)
		if name != "" {
			p.Point = "" // the name of the procedure, not a position
		}
		switch p.Intent {
		case "ready", "takeoff", "airborne", "startup", "goaround", "mayday", "pan":
		default:
			p.Intent, p.Score = "local", 2
		}
	}
	return p
}

// readValues reads the runway, the kind of landing, the distance, the direction and the
// point in the normalised phrase.
func readValues(p *Parsed, n string, f *geo.Airfield) {
	n = reInterval.ReplaceAllString(n, "") // "trail departure 10 seconds": not a runway
	vals := Corrected(n)
	if p.Runway = runwayIn(vals); p.Runway == "" {
		p.Runway = runwayIn(n)
	}
	// "runway 21 left": only where there are parallel runways.
	if p.Runway != "" && f != nil && len(f.Strips) > 1 {
		for _, m := range reRwySide.FindAllStringSubmatch(n, -1) {
			if x := m[1] + map[string]string{"left": "L", "right": "R", "center": "C"}[m[2]]; m[1] == p.Runway && m[3] == "" && f.StripOf(x) != nil {
				p.Runway = x
			}
		}
	}
	p.Kind = landingKind(n)
	p.Request = reReq.MatchString(n)
	if m := reDist.FindStringSubmatch(vals); m != nil {
		p.Dist, _ = strconv.ParseFloat(m[1], 64)
	}
	p.Dir = reDir.FindString(vals)
	for _, m := range rePoint.FindAllStringSubmatch(vals, -1) {
		p.Point = strings.ReplaceAll(m[1], "_", " ")
	}
}

// Corrected: a correction cancels what comes before it for the values, not for the intent.
func Corrected(n string) string {
	for _, k := range []string{" correction ", " i mean ", " sorry "} {
		if i := strings.LastIndex(n, k); i >= 0 {
			n = "correction " + n[i+len(k):]
		}
	}
	return n
}

// runwayIn returns the last runway mentioned.
func runwayIn(s string) string {
	if m := reRunway.FindAllStringSubmatch(s, -1); m != nil {
		return m[len(m)-1][1]
	}
	if m := reBare.FindAllStringSubmatch(s, -1); m != nil && m[len(m)-1][2] == "" {
		return m[len(m)-1][1]
	}
	return ""
}

func landingKind(n string) string {
	switch {
	case strings.Contains(n, "touchandgo"), strings.Contains(n, "the option"):
		return "tg"
	case strings.Contains(n, "lowpass"):
		return "low"
	case strings.Contains(n, "full stop"):
		return "stop"
	}
	return ""
}

// intentScores scores each intent, by the rules and by likeness to the typical phrases.
func intentScores(p *Parsed, n string) map[string]float64 {
	score := map[string]float64{}
	for _, r := range rules {
		if r.re.MatchString(n) {
			if r.intent == "circuits" {
				p.Circuits = true
			}
			score[r.intent] = math.Max(score[r.intent], r.w)
		}
	}
	for _, in := range []string{"altimeter", "wind", "info", "transq", "freqq", "codeq"} {
		if score[in] > 0 {
			delete(score, "sayagain") // "say again the QNH": one item, not the whole message
		}
	}
	realOnly(score, n)
	lifeLike(score, n, p.Request)
	p.Pan = score["pan"] > 0
	if reNoAsk.MatchString(n) {
		delete(score, "freqq") // the pilot is leaving the frequency, not asking for it
	}
	for in, l := range examples {
		for _, e := range l {
			if s := similarity(n, e); s > 0.5 {
				score[in] = math.Max(score[in], 0.35+0.5*s)
			}
		}
	}
	return score
}

// rank keeps the two most likely intents, given what the flight phase makes likely.
func rank(p *Parsed, score, prior map[string]float64) {
	for in, s := range score {
		s *= 1 + prior[in]
		if s > p.Score || s == p.Score && in < p.Intent {
			p.Alt, p.AltScore = p.Intent, p.Score
			p.Intent, p.Score = in, s
		} else if s > p.AltScore {
			p.Alt, p.AltScore = in, s
		}
	}
}
