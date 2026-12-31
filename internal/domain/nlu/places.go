package nlu

import (
	"regexp"
	"strings"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

var stationWords = map[string]bool{"tower": true, "ground": true, "approach": true, "airport": true, "airfield": true, "radio": true, "control": true}

func station1(t []string, f *geo.Airfield) ([]string, *geo.Airfield, string) {
	k := 0
	for k < len(t)-1 && (t[k] == "roger" || t[k] == "wilco" || t[k] == "copy" || t[k] == "ok" || t[k] == "okay") {
		k++
	}
	if len(t) > 0 && notCall[t[k]] {
		return t, nil, "" // "contact Kutaisi Tower on 134.0": an instruction read back, not a call
	}
	for i := 0; i < len(t) && i < 6 && !(t[i][0] >= '0' && t[i][0] <= '9'); i++ {
		if !stationWords[t[i]] {
			continue
		}
		from := 0
		for from < i && (t[from] == "hello" || t[from] == "hi" || t[from] == "good" || t[from] == "morning" || t[from] == "evening" || t[from] == "afternoon" || t[from] == "day") {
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
		cue := i > 0 && pointCue[t[i-1]]
		var hit *geo.Point
		used, bd := 0, 1.0
		for n := 1; n <= 3 && i+n <= len(t); n++ {
			h := strings.Join(t[i:i+n], "")
			// Right after "point", the choice is narrow: a larger gap is tolerated.
			sure := i > 0 && (t[i-1] == "point" || t[i-1] == "points" || t[i-1] == "pointa")
			after := i+n < len(t) && (t[i+n] == "point" || t[i+n] == "entry")
			common := english(h)
			for k := range f.Points {
				p := &f.Points[k]
				j := Joined(p.Name)
				limit := 0.36
				word := english(j)
				if word || strings.Contains(p.Name, " ") || len(j) < 5 {
					limit = 0.13
				}
				if common || vocabSet[h] {
					limit = 0.01
				}
				if h == j && !Directions[j] && j != Joined(f.Name) && j != "foxtrot" || cue || after {
					if cue && !Directions[j] && !vocabSet[h] && !word {
						limit = max(limit, 0.3)
						if sure {
							limit = 0.55
						}
					}
				} else if Directions[j] || j == Joined(f.Name) || word {
					continue
				}
				g := nameGap(h, j)
				if sure && len(h) >= 3 && strings.HasPrefix(j, h) {
					g = min(g, 0.5) // name cut short
				}
				if g < limit && (g < bd || g == bd && n > used) {
					hit, used, bd = p, n, g
				}
			}
		}
		if hit != nil {
			if len(o) > 0 && o[len(o)-1] == "point" {
				o = o[:len(o)-1]
			}
			if len(o) > 0 && o[len(o)-1] == "overhead" {
				o[len(o)-1] = "over" // overhead the point, not the airfield
			}
			o = append(o, "point_"+strings.ReplaceAll(hit.Key, " ", "_"))
			i += used - 1
			if i+1 < len(t) && t[i+1] == "point" {
				i++
			}
			continue
		}
		found := false
		for n := min(3, len(t)-i); n > 0 && !found; n-- {
			h := strings.Join(t[i:i+n], "")
			common := english(h)
			if len(h) < 5 || vocabSet[h] || common && FieldKeys()[h] == nil {
				continue
			}
			if x := closest(h, f, 0.2); x != nil {
				o, i, found = append(o, Joined(x.Name)), i+n-1, true
			}
		}
		if !found {
			o = append(o, t[i])
		}
	}
	return o
}

var (
	reRwySide = regexp.MustCompile(`\b(\d{1,2}) (left|right|center)\b( (?:hand|downwind|base|turn|break|circuit|pattern|traffic))?`)
	reRunway  = regexp.MustCompile(`\brunway (\d{1,3})\b`)
	reBare    = regexp.MustCompile(`\b(?:land|landing|takeoff|final|base|downwind|initial|touchandgo|lowpass|correction|short|lineup|departure) (?:on )?(\d{2})\b(?: (miles|feet))?`)
	reDist    = regexp.MustCompile(`\b(\d+(?:\.\d+)?) miles\b`)
	reDir     = regexp.MustCompile(`\b(northeast|northwest|southeast|southwest|north|south|east|west)\b`)
	rePoint   = regexp.MustCompile(`\bpoint_(\w+)`)
	// "will report on final" announces a future message, not a position.
	reFuture = regexp.MustCompile(`\b(will|ill|wilco) (report|call)( you)?( (?:on|at|in|the|when|established|turning|left|right|short|point_\w+|final|base|downwind|initial))*`)
	reReq    = regexp.MustCompile(`\b(request|requesting|like|want|may|can|could|prefer|permission|possible)\b`)
)

// RouteStation recognises "Rostov Control", "Kingpin" or "Military" at the start.
func RouteStation(t []string, f *geo.Airfield) ([]string, string) {
	best, svc, used := 0.42, "", 0
	for _, z := range geo.Zones {
		if z.Map != f.Map || z.Old {
			continue
		}
		for _, v := range []string{station.Civil, station.Military} {
			w := strings.Fields(strings.ToLower(z.Station(v)))
			last := w[len(w)-1]
			for n := 1; n <= 4 && n <= len(t); n++ {
				if len(w) == 1 { // callsign alone, like "Kingpin"
					if g := nameGap(strings.Join(t[:n], ""), last); n < 3 && g < min(best, 0.3) {
						best, svc, used = g, v, n
					}
					continue
				}
				end := t[n-1]
				if end == "centre" {
					end = "center"
				}
				if n < 2 || end != last && !(end == "control" && (last == "radar" || last == "center")) || n < len(t) && t[n] == "zone" {
					continue
				}
				if g := nameGap(strings.Join(t[:n-1], ""), strings.Join(w[:len(w)-1], "")); g < best {
					best, svc, used = g, v, n
				}
			}
		}
	}
	if svc != "" {
		return t[used:], svc
	}
	if len(t) > 1 && t[0] == "military" && t[1] != "zone" {
		if t[1] == "control" {
			return t[2:], station.Military
		}
		return t[1:], station.Military
	}
	if len(t) > 1 && t[0] == "civil" && (t[1] == "control" || t[1] == "radar") {
		return t[2:], station.Civil
	}
	return t, ""
}
