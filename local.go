package main

import (
	_ "embed"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Procédures locales : départs et retours à vue nommés, propres à une base.

//go:embed assets/procedures.txt
var localText string

type localProc struct {
	Name, Way string // Way : sens de piste, « 21 »
	Rec       bool
	Report    string // point à rappeler, pour un retour
	Text      string
	alts      []string
}

type localField struct {
	calm           string
	tail           float64
	circuit        int
	points         [][3]any // nom, latitude, longitude
	procs          []localProc
	mapName, field string
}

func parseLocal(s string) (l []localField) {
	alts := map[string][]string{}
	for _, x := range strings.Split(s, "\n") {
		x = strings.TrimSpace(x)
		if x == "" || x[0] == '#' {
			continue
		}
		if x[0] == '[' {
			if a, b, ok := strings.Cut(strings.Trim(x, "[]"), "|"); ok {
				l = append(l, localField{mapName: strings.TrimSpace(a), field: strings.TrimSpace(b)})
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
			p := localProc{Name: name, Rec: k == "rec"}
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
			p.alts = alts[k+name]
			f.procs = append(f.procs, p)
		}
	}
	return
}

var reLocal = map[string]*regexp.Regexp{} // une expression par terrain

const localKind = `(?:low |north |west |one |two |three |four |five )?(departures?|recover(?:y|ies)|arrivals?|transition|route)`

var reLocalList = regexp.MustCompile(`\b(what|which|say|list|available|any)\b.*\b(departures|departure are|recoveries|arrivals|local procedures?|vfr procedures?)\b`)

// useLocal installe les procédures dans les terrains. À appeler une fois, avant
// toute conversation.
func useLocal(text string) {
	for _, l := range parseLocal(text) {
		f := fieldNamed(l.mapName, l.field)
		if f == nil {
			continue
		}
		var names []string
		for _, p := range l.procs {
			names = append(names, p.alts...)
		}
		slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
		if len(names) > 0 {
			n := strings.Join(slices.Compact(names), "|")
			reLocal[f.Map+f.Name] = regexp.MustCompile(`\b(` + n + `) ` + localKind + `\b|\b(?:recover|recovering|return\w*|depart\w*) (?:via|by|on) (?:the )?(` + n + `)\b`)
		}
		for _, s := range f.Strips {
			s.locals, s.tailMax = l.procs, l.tail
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
					s.Points = append(s.Points, Point{Name: n, Key: strings.ToLower(n), Pos: s.Local(p[1].(float64), p[2].(float64))})
				}
			}
		}
	}
	nameCache.Clear()
}

func init() { useLocal(localText) }

// loadLocal ajoute ou remplace par le fichier du pilote.
func loadLocal(path string) {
	if b, err := os.ReadFile(path); err == nil {
		useLocal(string(b))
	}
}

// localAsk cherche une procédure nommée dans un message.
func localAsk(f *Airfield, norm string) (name string, rec, ok bool) {
	if f == nil {
		return
	}
	norm = strings.ReplaceAll(norm, "point_", "")
	if re := reLocal[f.Map+f.Name]; re != nil {
		if m := re.FindStringSubmatch(norm); m != nil {
			said := m[1] + m[3]
			rec = strings.HasPrefix(m[2], "recover") || strings.HasPrefix(m[2], "arriv") || m[3] != "" && !strings.HasPrefix(m[0], "depart")
			for _, want := range []bool{true, false} { // le genre demandé d'abord
				for _, p := range f.locals {
					if slices.Contains(p.alts, said) && (p.Rec == rec) == want {
						return p.Name, p.Rec, true
					}
				}
			}
		}
	}
	return "", false, len(f.locals) > 0 && reLocalList.MatchString(norm)
}

func (a *Airfield) localFor(name string, rec bool, rwy string) *localProc {
	for i := range a.locals {
		if p := &a.locals[i]; p.Rec == rec && (name == "" || p.Name == name) && strings.HasPrefix(rwy, p.Way) {
			return p
		}
	}
	return nil
}

func (a *Airfield) localNames(rec bool, rwy string) string {
	var l []string
	for _, p := range a.locals {
		if p.Rec == rec && strings.HasPrefix(rwy, p.Way) {
			l = append(l, p.Name)
		}
	}
	if len(l) == 0 {
		return ""
	}
	return strings.Join(l, " or ")
}

// local traite un départ ou un retour nommé. Vrai si le message est traité.
func (e *Engine) local(p *Pilot, q Parsed, o *Track) bool {
	name, rec := q.Local, q.LocalRec
	ground := o != nil && o.Ground
	if q.Intent != "local" {
		if name != "" && !rec && ground {
			p.local = name
		}
		return false
	}
	if name == "" {
		rec = !ground && !strings.Contains(q.Norm, "departure")
	}
	arr, dep := e.Runways()
	rwy := dep
	if rec {
		rwy = arr
	}
	if q.Runway != "" {
		rwy = q.Runway
	} else if p.Rwy != "" && (rec == !ground) {
		rwy = p.Rwy
	}
	kind := "departure"
	if rec {
		kind = "recovery"
	}
	if name == "" {
		if l := e.F.localNames(rec, rwy); l != "" {
			e.say(p, "", "", "runway %s in use, %s available, %s", rwy, kind, l)
		} else {
			e.say(p, "", "", "no published %s for runway %s", kind, rwy)
		}
		return true
	}
	pr := e.F.localFor(name, rec, rwy)
	switch {
	case pr == nil:
		if l := e.F.localNames(rec, rwy); l != "" {
			e.say(p, "", "", "unable %s %s, runway %s in use, %s available, %s", name, kind, rwy, kind, l)
		} else {
			e.say(p, "", "", "unable %s %s, runway %s in use", name, kind, rwy)
		}
	case !rec:
		p.local = pr.Name
		text := fmt.Sprintf("%s departure approved runway %s, %s", pr.Name, rwy, pr.Text)
		if ground && (p.Phase == phNew || p.Phase == phStart) && strings.Contains(q.Norm, "taxi") && !strings.Contains(q.Norm, "after") {
			p.Rwy = rwy
			p.pre = text + ", "
			q.Intent = "taxi"
			e.taxi(p, q)
			return true
		}
		e.say(p, "local", rwy, "%s", text)
	default:
		if ground {
			e.say(p, "", "", "you appear to be on the ground, say your request")
			return true
		}
		p.stopIFR(true)
		p.Rwy, p.Phase, p.Pending, p.Vector = rwy, phInbound, "", false
		p.Overhead = !strings.Contains(q.Norm, "straightin")
		rep := "report 10 miles"
		p.via = ""
		if pt := e.F.Point(strings.ToLower(pr.Report)); pt != nil {
			p.via, p.viaAt, rep = pt.Key, time.Time{}, "report point "+pt.Name
		}
		e.say(p, "join", rwy, "%s recovery approved runway %s, %s%s%s, %s%s", pr.Name, rwy, e.windText(), e.qnhText(), pr.Text, rep, e.trafficTail(p))
	}
	return true
}

// localTail rappelle le départ local dans l'autorisation de décollage.
func (e *Engine) localTail(p *Pilot) string {
	pr := e.F.localFor(p.local, false, p.Rwy)
	if p.local == "" || pr == nil {
		return ""
	}
	return ", " + pr.Name + " departure, report airborne"
}

// calmTail : vent arrière admis avant de changer de piste.
func (a *Airfield) calmTail(d float64) float64 { return math.Max(d, a.tailMax) }

// Noms de points écrits en code, tels qu'ils se prononcent.
var localSpoken = strings.NewReplacer("STRYK", "Strike", "FYTTR", "Fighter", "ACTON", "Acton", "FLEX", "Flex", "DREAM", "Dream", "CRAIG", "Craig", " DME", " D M E")
