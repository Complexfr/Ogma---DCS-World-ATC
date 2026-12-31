package atc

import (
	"math"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// ---- Runway crossing -------------------------------------------------------

// CrossName names the runway to cross by the end nearest the crossing: the same
// name from the first instruction to the last.
func (e *Engine) CrossName(p *Pilot, s *geo.Airfield) string {
	for i := 1; i < len(p.crossPath); i++ {
		d1, c1 := s.Rel(s.RwyA, s.Local(e.F.Geo(p.crossPath[i-1])))
		d2, c2 := s.Rel(s.RwyA, s.Local(e.F.Geo(p.crossPath[i])))
		if c1*c2 < 0 {
			if d := d1 + (d2-d1)*c1/(c1-c2); d < 60 && -d < s.Length+60 {
				if -d > s.Length/2 {
					return s.RwyB
				}
				return s.RwyA
			}
		}
	}
	return s.RwyA
}

// crossText announces the first runway not to be crossed without clearance.
func (e *Engine) crossText(p *Pilot, path []geo.Vec) string {
	p.Cross, p.crossed, p.crossPath = e.F.Crossed(path), false, path
	if len(p.Cross) == 0 {
		return ""
	}
	return ", hold short runway " + e.CrossName(p, p.Cross[0])
}

// stripBusy tells who prevents crossing a runway.
func (e *Engine) stripBusy(p *Pilot, s *geo.Airfield) string {
	for _, t := range e.Others(p) {
		x := *t
		x.Pos = s.Local(e.F.Geo(t.Pos))
		if x.OnRunway(s) && x.GS > 5 {
			return traffic.SpokenType(t.Type) + " on the runway"
		}
		for _, r := range []string{s.RwyA, s.RwyB} {
			if l, d := x.Leg(s, r); l == "final" && d < 3*geo.Nm {
				return finalText(&x, d)
			}
		}
	}
	if s == e.F {
		if t := e.holder(); t != nil && t.ID != p.ID {
			return traffic.SpokenType(t.Type) + " on the runway"
		}
	}
	return ""
}

// crossing clears or refuses the crossing when nearing the runway.
func (e *Engine) crossing(p *Pilot, o *traffic.Track) {
	if len(p.Cross) == 0 || !o.Ground {
		return
	}
	if !p.crossed && p.Hold != nil && !p.Hold.Loose && o.Pos.Sub(p.Hold.Pos).Len() < 120 {
		p.Cross = nil // reached the holding point: nothing left to cross
		return
	}
	s := p.Cross[0]
	pos := s.Local(e.F.Geo(o.Pos))
	d, c := s.Rel(s.RwyA, pos)
	if p.crossed { // cleared: the runway is behind as soon as you move away from it on the other side
		if c*p.crossSide < 0 && math.Abs(c) > 50 {
			p.Cross, p.crossed = p.Cross[1:], false
			if len(p.Cross) > 0 {
				rw := e.CrossName(p, p.Cross[0])
				e.say(p, "hold", rw, "hold short runway %s", rw)
			}
		}
		return
	}
	if math.Abs(c) > 190 || d > 200 || -d > s.Length+200 {
		return
	}
	rw := e.CrossName(p, s)
	if why := e.stripBusy(p, s); why != "" {
		if e.Once(p, "cross"+rw, 45*time.Second) {
			e.say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		}
		return
	}
	p.crossed, p.crossSide = true, c
	e.say(p, "hold", rw, "cross runway %s", rw)
}

// stillCrossing: "ready" while a runway is still to be crossed before the holding
// point. Crossing first, line-up next.
func (e *Engine) stillCrossing(p *Pilot) bool {
	o := e.track(p)
	if len(p.Cross) == 0 || o == nil || o.OnRunway(e.F) || p.Hold != nil && o.Pos.Sub(p.Hold.Pos).Len() < 120 {
		return false
	}
	s := p.Cross[0]
	rw := e.CrossName(p, s)
	if why := e.stripBusy(p, s); why != "" && !p.crossed {
		e.say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		return true
	}
	if !p.crossed {
		_, c := s.Rel(s.RwyA, s.Local(e.F.Geo(o.Pos)))
		p.crossed, p.crossSide = true, c
	}
	e.say(p, "hold", rw, "cross runway %s, report ready at the holding point", rw)
	return true
}

// askCross answers "request cross runway" when the route crosses one.
func (e *Engine) askCross(p *Pilot, rwy string) bool {
	o := e.track(p)
	if len(p.Cross) == 0 || o == nil || rwy != "" && !strings.EqualFold(p.Cross[0].Runway(rwy), p.Cross[0].RwyA) && p.Cross[0].Runway(rwy) == "" {
		return false
	}
	s := p.Cross[0]
	rw := e.CrossName(p, s)
	if why := e.stripBusy(p, s); why != "" && !p.crossed {
		e.say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		return true
	}
	if !p.crossed {
		_, c := s.Rel(s.RwyA, s.Local(e.F.Geo(o.Pos)))
		p.crossed, p.crossSide = true, c
	}
	e.say(p, "hold", rw, "cross runway %s", rw)
	return true
}

// alsoRunway: the instruction last also mentioned runway rwy, to hold short of or
// to cross. Both ends of a runway count as the same.
func (e *Engine) alsoRunway(last, rwy, main string) bool {
	if rwy == "" || main == "" || rwy == main || !strings.Contains(last, "hold short") && !strings.Contains(last, "cross runway") {
		return false
	}
	bare := func(s string) string { return strings.TrimLeft(strings.TrimRight(s, "LRC"), "0") }
	for _, m := range geo.ReRunways.FindAllStringSubmatch(last, -1) {
		if bare(m[1]) == bare(rwy) {
			return true
		}
		if s := e.F.StripOf(m[1]); s != nil && s != e.F && s.Runway(rwy) != "" {
			return true
		}
	}
	return false
}
