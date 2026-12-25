package main

import (
	"math"
	"strings"
	"time"
)

var heavyTypes = []string{"C-17", "IL-76", "IL-78", "A-50", "E-3", "KC-", "KC1", "B-52", "B-1B", "TU-", "AN-30", "YAK-40", "C-5", "C-135"}

// heavy : appareils dont la turbulence de sillage gêne un chasseur.
func (t *Track) heavy() bool {
	u := strings.ToUpper(t.Type)
	for _, h := range heavyTypes {
		if strings.HasPrefix(u, h) && !strings.HasPrefix(u, "TU-22") {
			return true
		}
	}
	return false
}

// wake ajoute l'avertissement de turbulence derrière un gros porteur qui vient
// de partir ou qui se pose devant.
func (e *Engine) wake(p *Pilot, dep bool) string {
	o := e.track(p)
	for _, t := range e.others(p) {
		if !t.heavy() {
			continue
		}
		d, c := e.F.Rel(p.Rwy, t.Pos)
		switch {
		case t.Ground && t.onRunway(e.F) || !t.Ground && d < 0 && -d < 8*nm && math.Abs(c) < 2*nm && t.agl(e.F) < 6000 && math.Abs(angDiff(t.Trk, e.F.RwyHdg(p.Rwy))) < 60:
			return ", caution wake turbulence, departing " + spokenType(t.Type)
		case !dep && !t.Ground && o != nil:
			if l, x := t.Leg(e.F, p.Rwy); l == "final" {
				if y, _ := e.F.Rel(p.Rwy, o.Pos); x < y {
					return ", caution wake turbulence, " + spokenType(t.Type) + " ahead"
				}
			}
		}
	}
	return ""
}

// minFuel : carburant minimum. Ce n'est pas une urgence : pas de priorité
// d'office, mais aucun détour.
func (e *Engine) minFuel(p *Pilot, q Parsed, o *Track) {
	if o != nil && o.Ground {
		e.say(p, "", "", "roger, say your intentions")
		return
	}
	switch p.Phase {
	case phInbound, phPattern, phCleared:
		p.Overhead, p.Circuits, p.Kind = false, false, "stop"
		if p.Phase == phCleared {
			e.say(p, "", "", "roger minimum fuel, you are cleared to land runway %s", p.Rwy)
			return
		}
		if o == nil {
			e.say(p, "", "", "roger minimum fuel, no delay expected")
			return
		}
		d := o.Pos.Sub(e.F.Center()).Len()
		n, a, _ := e.sequence(p, p.Rwy, d)
		if a != nil {
			e.say(p, "", "", "roger minimum fuel, number %d behind %s, declare emergency if unable to accept the delay", n, spokenType(a.Type))
			return
		}
		e.say(p, "", "", "roger minimum fuel, number 1, no delay expected, continue")
	default:
		e.setArr(p, q)
		p.Phase, p.via, p.viaAt, p.Kind = phInbound, "", time.Time{}, "stop"
		dir := ""
		if o != nil {
			v := e.F.Center().Sub(o.Pos)
			dir = "field heading " + e.mag(v.Hdg()) + ", " + miles(v.Len()) + ", "
		}
		e.say(p, "join", p.Rwy, "roger minimum fuel, no delay expected, %srunway %s, %sreport 5 mile final", dir, p.Rwy, e.windText())
	}
}
