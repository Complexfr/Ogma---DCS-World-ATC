package nlu

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"ogma/internal/domain/geo"
)

// localField is what procedures.txt says about an airfield.
type localField struct {
	calm           string
	tail           float64
	still          bool // tail is given, 0 included
	circuit        int
	points         []localPoint
	procs          []geo.LocalProc
	MapName, Field string
	good           int             // lines accepted
	refused        map[string]bool // words of the lines refused: what they were to replace is kept
}

// empty: every line was refused, there is nothing to install. A section without any line takes
// away the procedures.
func (l *localField) empty() bool { return l.good == 0 && len(l.refused) > 0 }

// listen prepares what recognises the procedures of an airfield in a message.
func (l *localField) listen(f *geo.Airfield) error {
	said := map[string]bool{}
	for _, p := range l.procs {
		for _, a := range p.Alts {
			said[regexp.QuoteMeta(a)] = true
		}
	}
	if len(said) == 0 {
		return nil
	}
	names := slices.Sorted(maps.Keys(said))
	slices.SortStableFunc(names, func(a, b string) int { return len(b) - len(a) }) // the longest first
	n := strings.Join(names, "|")
	re, err := regexp.Compile(`\b(` + n + `) ` + localKind + `\b|\b(?:recover|recovering|return\w*|depart\w*) (?:via|by|on) (?:the )?(` + n + `)\b`)
	if err != nil {
		return fmt.Errorf("%s: %w", f.Name, err)
	}
	reLocal[f.Map+f.Name] = re
	return nil
}

func (l *localField) install(s *geo.Airfield) {
	if len(l.procs) > 0 || !l.refused["dep"] && !l.refused["rec"] {
		s.Locals = l.procs
	}
	if l.still || !l.refused["tail"] {
		s.TailMax = l.tail
	}
	if l.circuit > 0 {
		s.CircuitFt = l.circuit
		s.MaxFt = max(s.MaxFt, l.circuit+1000)
	}
	for _, r := range []string{s.RwyA, s.RwyB} {
		if l.calm != "" && strings.HasPrefix(r, l.calm) {
			s.ArrCalm, s.DepCalm = r, r
		}
	}
	if len(l.points) > 0 {
		s.Points = nil
		for _, p := range l.points {
			s.Points = append(s.Points, geo.Point{Name: p.name, Key: strings.ToLower(p.name), Pos: s.Local(p.lat, p.lon)})
		}
	}
}
