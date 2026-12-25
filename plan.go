package main

import (
	"fmt"
	"math"
	"strings"
)

// FlightPlan est le plan de vol saisi dans la fenêtre.
type FlightPlan struct {
	Dest  *Airfield
	Level int
}

// navaid dicte les moyens de radionavigation du terrain, ou d'un autre s'il est
// nommé. Ils viennent des balises de DCS.
func (e *Engine) navaid(p *Pilot, q Parsed, o *Track) {
	f := e.F
	if d := destOf(q.Norm, e.F); d != nil {
		f = d
	}
	spell := func(s string) string { return strings.Join(strings.Split(strings.ToUpper(s), ""), " ") }
	var l []string
	add := func(kind, key string) {
		if v := f.Nav[key]; v != "" {
			s := kind + " " + v
			if key == "t" {
				s = kind + " channel " + strings.TrimSuffix(v, "X") + " X-ray"
			}
			if id := f.Nav[key+"i"]; id != "" {
				s += ", identifier " + spell(id)
			}
			l = append(l, s)
		}
	}
	add("TACAN", "t")
	add("V O R", "v")
	add("N D B", "n")
	rwys := f.runwayNames()
	if o == nil || p.Rwy != "" && f == e.F && f.ILS(p.Rwy) != "" {
		rwys = append([]string{}, p.Rwy)
	}
	for _, r := range rwys {
		if x := f.ILS(r); x != "" && len(l) < 5 {
			l = append(l, "I L S runway "+r+" "+x)
		}
	}
	if len(l) == 0 {
		e.say(p, "", "", "no navigation aid at %s", f.Name)
		return
	}
	e.say(p, "", "", "%s %s", f.Name, strings.Join(l, ", "))
}

// departQueue annonce le rang au départ quand d'autres avions roulent déjà ou
// attendent près de la piste, avec une attente de deux minutes par avion.
func (e *Engine) departQueue(p *Pilot) string {
	hold := e.holdPos(p, p.Rwy)
	n := 0
	for _, t := range e.others(p) {
		if !t.Ground || t.onRunway(e.F) {
			continue
		}
		v := hold.Sub(t.Pos)
		if v.Len() < 150 || t.GS > 4 && t.GS < 45 && v.Len() < 4000 && math.Abs(angDiff(t.Trk, v.Hdg())) < 70 {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	return fmt.Sprintf("number %d for departure, expect %d minutes delay, ", n+1, 2*n)
}
