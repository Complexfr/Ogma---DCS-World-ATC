package nlu

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ogma/assets"
	"ogma/internal/domain/geo"
)

// Local procedures: named visual departures and recoveries, specific to a base.

type localField struct {
	calm           string
	tail           float64
	circuit        int
	points         [][3]any // name, latitude, longitude
	procs          []geo.LocalProc
	MapName, Field string
}

func ParseLocal(s string) (l []localField) {
	alts := map[string][]string{}
	for _, x := range strings.Split(s, "\n") {
		x = strings.TrimSpace(x)
		if x == "" || x[0] == '#' {
			continue
		}
		if x[0] == '[' {
			if a, b, ok := strings.Cut(strings.Trim(x, "[]"), "|"); ok {
				l = append(l, localField{MapName: strings.TrimSpace(a), Field: strings.TrimSpace(b)})
				clear(alts)
			}
			continue
		}
		if len(l) == 0 {
			continue
		}
		f := &l[len(l)-1]
		k, v, _ := strings.Cut(x, " ")
		v = strings.TrimSpace(v)
		name, rest, _ := strings.Cut(v, "=")
		name = strings.TrimSpace(name)
		switch k {
		case "calm":
			f.calm = v
		case "tail":
			f.tail, _ = strconv.ParseFloat(v, 64)
		case "circuit":
			f.circuit, _ = strconv.Atoi(v)
		case "point":
			var la, lo float64
			if n, _ := fmt.Sscan(rest, &la, &lo); n == 2 && name != "" {
				f.points = append(f.points, [3]any{name, la, lo})
			}
		case "dep", "rec":
			c := strings.Split(rest, "|")
			for i := range c {
				c[i] = strings.TrimSpace(c[i])
			}
			p := geo.LocalProc{Name: name, Rec: k == "rec"}
			switch {
			case name != "" && !p.Rec && len(c) == 3:
				p.Way, p.Text = c[1], c[2]
			case name != "" && p.Rec && len(c) == 4:
				p.Way, p.Report, p.Text = c[1], c[2], c[3]
			default:
				continue
			}
			for _, a := range strings.Split(c[0], ",") {
				if a = strings.Join(strings.Fields(reClean.ReplaceAllString(strings.ToLower(a), " ")), " "); a != "" {
					alts[k+name] = append(alts[k+name], a)
				}
			}
			if len(alts[k+name]) == 0 {
				alts[k+name] = []string{strings.ToLower(name)}
			}
			p.Alts = alts[k+name]
			f.procs = append(f.procs, p)
		}
	}
	return
}

var reLocal = map[string]*regexp.Regexp{} // one expression per airfield

const localKind = `(?:low |north |west |one |two |three |four |five )?(departures?|recover(?:y|ies)|arrivals?|transition|route)`

var reLocalList = regexp.MustCompile(`\b(what|which|say|list|available|any)\b.*\b(departures|departure are|recoveries|arrivals|local procedures?|vfr procedures?)\b`)

// UseLocal installs the procedures in the airfields. Call it once, before any
// conversation.
func UseLocal(text string) {
	for _, l := range ParseLocal(text) {
		f := geo.FieldNamed(l.MapName, l.Field)
		if f == nil {
			continue
		}
		var names []string
		for _, p := range l.procs {
			names = append(names, p.Alts...)
		}
		slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
		if len(names) > 0 {
			n := strings.Join(slices.Compact(names), "|")
			reLocal[f.Map+f.Name] = regexp.MustCompile(`\b(` + n + `) ` + localKind + `\b|\b(?:recover|recovering|return\w*|depart\w*) (?:via|by|on) (?:the )?(` + n + `)\b`)
		}
		for _, s := range f.Strips {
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
					n := p[0].(string)
					s.Points = append(s.Points, geo.Point{Name: n, Key: strings.ToLower(n), Pos: s.Local(p[1].(float64), p[2].(float64))})
				}
			}
		}
	}
	nameCache.Clear()
}

func init() { UseLocal(assets.Procedures) }

// LocalAsk looks for a named procedure in a message.
func LocalAsk(f *geo.Airfield, norm string) (name string, rec, ok bool) {
	if f == nil {
		return
	}
	norm = strings.ReplaceAll(norm, "point_", "")
	if re := reLocal[f.Map+f.Name]; re != nil {
		if m := re.FindStringSubmatch(norm); m != nil {
			said := m[1] + m[3]
			rec = strings.HasPrefix(m[2], "recover") || strings.HasPrefix(m[2], "arriv") || m[3] != "" && !strings.HasPrefix(m[0], "depart")
			for _, want := range []bool{true, false} { // the requested kind first
				for _, p := range f.Locals {
					if slices.Contains(p.Alts, said) && (p.Rec == rec) == want {
						return p.Name, p.Rec, true
					}
				}
			}
		}
	}
	return "", false, len(f.Locals) > 0 && reLocalList.MatchString(norm)
}
