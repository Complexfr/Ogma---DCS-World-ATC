package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

// FlightPlan est ce que le contrôle retient du plan de vol déposé.
type FlightPlan struct {
	Dest  *Airfield
	Level int
	File  *filed // plan complet, nil pour un réglage ancien
	Save  func()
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

// ---- Le contrôle et le plan -------------------------------------------------

// filedPlan est le plan déposé pour ce théâtre.
func (e *Engine) filedPlan() *filed {
	if f := e.Plan.File; f != nil && f.Plan.Map == e.F.Map {
		return f
	}
	return nil
}

// planGreet accuse réception du plan au premier contact au sol.
func (e *Engine) planGreet(p *Pilot) {
	if f := e.filedPlan(); f != nil && !f.Told && f.Closed == "" && p.ID == "own" {
		f.Told = true
		p.pre += "flight plan received, "
		if f.Plan.N > 1 && p.Flight < 2 {
			p.Flight = f.Plan.N
		}
	}
}

var (
	rePlanClose = regexp.MustCompile(`\b(clos\w*|cancel\w*|terminat\w*)\b`)
	rePlanOpen  = regexp.MustCompile(`\b(activat\w*|open\w*)\b`)
	rePlanFile  = regexp.MustCompile(`\b(file|filing)\b`)
)

// planAsk répond à une question sur le plan de vol.
func (e *Engine) planAsk(p *Pilot, q Parsed) {
	f := e.filedPlan()
	said, text := e.hhmm()
	switch {
	case f == nil && rePlanFile.MatchString(q.Norm):
		e.say(p, "", "", "unable to copy a flight plan on this frequency, file it before the flight")
	case f == nil:
		e.say(p, "", "", "no flight plan on file")
	case rePlanClose.MatchString(q.Norm):
		if f.Closed == "" {
			f.Closed = text
			e.Plan.dirty()
		}
		e.say(p, "", "", "flight plan closed at %s", said)
	case f.Closed != "":
		e.say(p, "", "", "your flight plan is closed")
	case rePlanOpen.MatchString(q.Norm):
		if f.Active == "" {
			f.Active = text
			e.Plan.dirty()
		}
		e.say(p, "", "", "flight plan activated at %s", said)
	default:
		f.Told = true
		to, lvl, off := "", "", ""
		if d := e.Plan.Dest; d != nil {
			to = " to " + d.Name
		}
		if f.Plan.Level > 0 {
			lvl = ", " + levelText(f.Plan.Level)
		}
		if f.Plan.Off != "" {
			off = ", estimated off-block time " + strings.Replace(f.Plan.Off, ":", "", 1)
		}
		e.say(p, "", "", "flight plan on file%s%s%s", to, lvl, off)
	}
}

func (f FlightPlan) dirty() {
	if f.Save != nil {
		f.Save()
	}
}

// planTick active le plan au décollage et le ferme après l'atterrissage.
func (e *Engine) planTick(p *Pilot, o *Track, quiet bool) {
	f := e.filedPlan()
	if f == nil || f.Closed != "" || p.ID != "own" {
		return
	}
	said, text := e.hhmm()
	if !o.Ground {
		if f.Active == "" && o.agl(e.F) > 300 && o.GS > 60 {
			f.Active = text
			e.Plan.dirty()
		}
		return
	}
	d := e.Plan.Dest
	end := d != nil && e.F.main() == d || f.Plan.Alt != "" && e.F.main() == fieldNamed(f.Plan.Map, f.Plan.Alt)
	if f.Active == "" || !end || o.GS > 30 || o.onRunway(e.F) || !quiet || p.Phase != phRollout && !p.landed {
		return
	}
	f.Closed = text
	e.Plan.dirty()
	e.say(p, "", "", "flight plan closed at %s", said)
}
