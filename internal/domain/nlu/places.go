package nlu

import (
	"regexp"
	"slices"
	"strings"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

var stationWords = map[string]bool{"tower": true, "ground": true, "approach": true, "airport": true, "airfield": true, "radio": true, "control": true}

// Words said before the call itself.
var (
	ackWords   = map[string]bool{"roger": true, "wilco": true, "copy": true, "ok": true, "okay": true}
	greetWords = map[string]bool{"hello": true, "hi": true, "good": true, "morning": true, "evening": true, "afternoon": true, "day": true}
)

// station1 finds the airfield called at the start of the message and removes it.
func station1(t []string, f *geo.Airfield) ([]string, *geo.Airfield, string) {
	k := 0
	for k < len(t)-1 && ackWords[t[k]] {
		k++
	}
	if len(t) > 0 && notCall[t[k]] {
		return t, nil, "" // "contact Kutaisi Tower on 134.0": an instruction read back, not a call
	}
	for i := 0; i < len(t) && i < 6 && !(t[i][0] >= '0' && t[i][0] <= '9'); i++ {
		if stationWords[t[i]] {
			return stationNamed(t, i, f)
		}
	}
	return fieldNamed(t, f)
}

// fieldNamed reads a call that gives only the name of the airfield.
func fieldNamed(t []string, f *geo.Airfield) ([]string, *geo.Airfield, string) {
	for n := min(3, len(t)); n > 0; n-- { // "Kobuleti, Colt 1-1..."
		h := strings.Join(t[:n], "")
		common := english(h)
		limit := 0.26
		if common || vocabSet[h] || len(h) < 4 {
			limit = 0.06
		}
		if x := closest(h, f, limit); x != nil && t[0][0] > '9' {
			return t[n:], x, ""
		}
	}
	return t, nil, ""
}

// stationNamed reads the call when word i is a station word: "hello Batumi tower", or
// "tower" alone.
func stationNamed(t []string, i int, f *geo.Airfield) ([]string, *geo.Airfield, string) {
	from := 0
	for from < i && greetWords[t[from]] {
		from++
	}
	head := t[from:i]
	if len(head) == 0 {
		if from == 0 && (i+1 < len(t)) {
			return t[1:], nil, svcOf(t[0])
		}
		return t, nil, ""
	}
	plain := true
	for _, w := range head {
		plain = plain && vocabSet[w]
	}
	if plain && FieldKeys()[strings.Join(head, "")] == nil {
		return t, nil, "" // "request overhead approach"
	}
	if x := closest(strings.Join(head, ""), f, 0.6); x != nil {
		return append(append([]string{}, t[:from]...), t[i+1:]...), x, svcOf(t[i])
	}
	return t, nil, ""
}

func svcOf(w string) string {
	switch w {
	case "tower", "ground", "approach":
		return w
	}
	return ""
}

var pointCue = map[string]bool{"point": true, "points": true, "over": true, "at": true, "via": true, "report": true, "reporting": true, "entry": true, "passing": true, "reaching": true, "exit": true, "overhead": true, "to": true, "position": true, "by": true, "pointa": true, "approaching": true, "through": true}

var Directions = map[string]bool{"north": true, "south": true, "east": true, "west": true, "northeast": true}

// places replaces reporting points and airfields with a single form.
func places(t []string, f *geo.Airfield) []string {
	var o []string
	for i := 0; i < len(t); i++ {
		if t[i][0] >= '0' && t[i][0] <= '9' {
			o = append(o, t[i])
			continue
		}
		if p, used := pointAt(t, i, f); p != nil {
			o = addPoint(o, p)
			i += used - 1
			if i+1 < len(t) && t[i+1] == "point" {
				i++
			}
			continue
		}
		if name, used := fieldAt(t, i, f); used > 0 {
			o = append(o, name)
			i += used - 1
			continue
		}
		o = append(o, t[i])
	}
	return o
}

// addPoint adds a reporting point to the words kept.
func addPoint(o []string, p *geo.Point) []string {
	if len(o) > 0 && o[len(o)-1] == "point" {
		o = o[:len(o)-1]
	}
	if len(o) > 0 && o[len(o)-1] == "overhead" {
		o[len(o)-1] = "over" // overhead the point, not the airfield
	}
	return append(o, "point_"+strings.ReplaceAll(p.Key, " ", "_"))
}

// fieldAt finds the airfield named from word i, and how many words name it.
func fieldAt(t []string, i int, f *geo.Airfield) (string, int) {
	for n := min(3, len(t)-i); n > 0; n-- {
		h := strings.Join(t[i:i+n], "")
		common := english(h)
		if len(h) < 5 || vocabSet[h] || common && FieldKeys()[h] == nil {
			continue
		}
		if x := closest(h, f, 0.2); x != nil {
			return Joined(x.Name), n
		}
	}
	return "", 0
}

// pointWords is a group of words that may name a reporting point.
type pointWords struct {
	h      string // the words, joined
	common bool   // ordinary English or radio word
	cue    bool   // after a word that announces a place
	sure   bool   // right after "point"
	after  bool   // before "point" or "entry"
}

// pointAt finds the reporting point named from word i, and how many words name it.
func pointAt(t []string, i int, f *geo.Airfield) (hit *geo.Point, used int) {
	bd := 1.0
	for n := 1; n <= 3 && i+n <= len(t); n++ {
		w := pointWords{h: strings.Join(t[i:i+n], "")}
		if i > 0 {
			w.cue = pointCue[t[i-1]]
			w.sure = t[i-1] == "point" || t[i-1] == "points" || t[i-1] == "pointa"
		}
		w.after = i+n < len(t) && (t[i+n] == "point" || t[i+n] == "entry")
		w.common = english(w.h) || vocabSet[w.h]
		for k := range f.Points {
			p := &f.Points[k]
			g, ok := pointGap(w, p, f)
			if ok && (g < bd || g == bd && n > used) {
				hit, used, bd = p, n, g
			}
		}
	}
	return
}

// pointGap returns the gap between the words and the name of a point, and whether it is
// small enough.
func pointGap(w pointWords, p *geo.Point, f *geo.Airfield) (float64, bool) {
	j := Joined(p.Name)
	word := english(j)
	// The name of a direction or of the airfield is a point only if something announces it,
	// and an English word only if it is exact.
	vague := Directions[j] || j == Joined(f.Name)
	if !w.cue && !w.after && (vague || word && (w.h != j || j == "foxtrot")) {
		return 0, false
	}
	g := nameGap(w.h, j)
	if w.sure && len(w.h) >= 3 && strings.HasPrefix(j, w.h) {
		g = min(g, 0.5) // name cut short
	}
	return g, g < pointLimit(w, p, word)
}

// pointLimit is the largest gap accepted between the words and the name of a point. word:
// the name is an English word.
func pointLimit(w pointWords, p *geo.Point, word bool) float64 {
	j, limit := Joined(p.Name), 0.36
	if word || strings.Contains(p.Name, " ") || len(j) < 5 {
		limit = 0.13
	}
	if w.common {
		limit = 0.01
	}
	if w.cue && !Directions[j] && !vocabSet[w.h] && !word {
		limit = max(limit, 0.3)
		if w.sure {
			limit = 0.55 // right after "point", the choice is narrow: a larger gap is tolerated
		}
	}
	return limit
}

var (
	reRwySide  = regexp.MustCompile(`\b(\d{1,2}) (left|right|center)\b( (?:hand|downwind|base|turn|break|circuit|pattern|traffic))?`)
	reRunway   = regexp.MustCompile(`\brunway (\d{1,3})\b`)
	reInterval = regexp.MustCompile(`\b\d{1,3} seconds?\b`)
	reBare     = regexp.MustCompile(`\b(?:land|landing|takeoff|final|base|downwind|initial|touchandgo|lowpass|correction|short|lineup|departure) (?:on )?(\d{2})\b(?: (miles|feet))?`)
	reDist     = regexp.MustCompile(`\b(\d+(?:\.\d+)?) miles\b`)
	reDir      = regexp.MustCompile(`\b(northeast|northwest|southeast|southwest|north|south|east|west)\b`)
	rePoint    = regexp.MustCompile(`\bpoint_(\w+)`)
	// "will report on final" announces a future message, not a position.
	reFuture = regexp.MustCompile(`\b(will|ill|wilco) (report|call)( you)?( (?:on|at|in|the|when|established|turning|left|right|short|point_\w+|final|base|downwind|initial))*`)
	reReq    = regexp.MustCompile(`\b(request|requesting|like|want|may|can|could|prefer|permission|possible|you confirm)\b`)
)

// RouteStation recognises "Rostov Control", "Kingpin" or "Military" at the start.
func RouteStation(t []string, f *geo.Airfield) ([]string, string) {
	best, svc, used := 0.42, "", 0
	for _, z := range geo.ZonesOn(f.Map) {
		for _, v := range z.Services() {
			w := strings.Fields(strings.ToLower(z.Station(v)))
			for n := 1; n <= 4 && n <= len(t); n++ {
				if g, ok := stationGap(t, n, w); ok && g < best {
					best, svc, used = g, v, n
				}
			}
		}
	}
	if svc != "" {
		return t[used:], svc
	}
	return plainStation(t)
}

// stationGap compares the first n words with the name of a station. ok is false when they
// cannot be this name.
func stationGap(t []string, n int, w []string) (gap float64, ok bool) {
	last := w[len(w)-1]
	if len(w) == 1 { // callsign alone, like "Kingpin"
		g := nameGap(strings.Join(t[:n], ""), last)
		return g, n < 3 && g < 0.3
	}
	end := t[n-1]
	if end == "centre" {
		end = "center"
	}
	if n < 2 || end != last && !(end == "control" && (last == "radar" || last == "center")) || n < len(t) && t[n] == "zone" || end == "information" && n < len(t) && isLetter(t[n]) {
		return 0, false
	}
	return nameGap(strings.Join(t[:n-1], ""), strings.Join(w[:len(w)-1], "")), true
}

// isLetter says whether a word is one of the phonetic alphabet: "Batumi information Bravo" is the
// recorded information of an airfield, not a station.
func isLetter(w string) bool {
	return slices.Contains(phrase.Alphabet, w) || w == "alpha" || w == "juliet"
}

// plainStation recognises "Military", "Military Control", "Flight Information" and "Civil Control".
func plainStation(t []string) ([]string, string) {
	if len(t) < 2 {
		return t, ""
	}
	switch {
	case t[0] == "military" && t[1] == "control":
		return t[2:], station.Military
	case t[0] == "military" && t[1] != "zone":
		return t[1:], station.Military
	case t[0] == "flight" && t[1] == "information" && (len(t) < 3 || t[2] != "service"):
		return t[2:], station.Info
	case t[0] == "civil" && (t[1] == "control" || t[1] == "radar"):
		return t[2:], station.Civil
	}
	return t, ""
}
