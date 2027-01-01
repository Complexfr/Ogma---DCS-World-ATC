package nlu

import (
	"regexp"
	"slices"
	"strings"

	"ogma/internal/domain/geo"
)

// localField is what procedures.txt says about an airfield.
type localField struct {
	calm           string
	tail           float64
	circuit        int
	points         []localPoint
	procs          []geo.LocalProc
	MapName, Field string
}

// listen prepares what recognises the procedures of an airfield in a message.
func (l *localField) listen(f *geo.Airfield) {
	var names []string
	for _, p := range l.procs {
		for _, a := range p.Alts {
			names = append(names, regexp.QuoteMeta(a))
		}
	}
	if len(names) == 0 {
		return
	}
	slices.SortStableFunc(names, func(a, b string) int { return len(b) - len(a) })
	n := strings.Join(slices.Compact(names), "|")
	reLocal[f.Map+f.Name] = regexp.MustCompile(`\b(` + n + `) ` + localKind + `\b|\b(?:recover|recovering|return\w*|depart\w*) (?:via|by|on) (?:the )?(` + n + `)\b`)
}

func (l *localField) install(s *geo.Airfield) {
	s.Locals, s.TailMax = l.procs, l.tail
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
