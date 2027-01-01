package tower

import (
	"math"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// ---- Runway crossing -------------------------------------------------------

// CrossName names the runway to cross by the end nearest the crossing: the same
// name from the first instruction to the last.
func (e *Ground) CrossName(p *model.Pilot, s *geo.Airfield) string {
	for i := 1; i < len(p.CrossPath); i++ {
		d1, c1 := s.Rel(s.RwyA, s.Local(e.F.Geo(p.CrossPath[i-1])))
		d2, c2 := s.Rel(s.RwyA, s.Local(e.F.Geo(p.CrossPath[i])))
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
func (e *Ground) crossText(p *model.Pilot, path []geo.Vec) string {
	p.Cross, p.Crossed, p.CrossPath = e.F.Crossed(path), false, path
	if len(p.Cross) == 0 {
		return ""
	}
	return ", hold short runway " + e.CrossName(p, p.Cross[0])
}

// Crossing clears or refuses the crossing when nearing the runway.
func (e *Ground) Crossing(p *model.Pilot, o *traffic.Track) {
	if len(p.Cross) == 0 || !o.Ground {
		return
	}
	if !p.Crossed && p.Hold != nil && !p.Hold.Loose && o.Pos.Sub(p.Hold.Pos).Len() < config.Taxi.AtHold {
		p.Cross = nil // reached the holding point: nothing left to cross
		return
	}
	s := p.Cross[0]
	pos := s.Local(e.F.Geo(o.Pos))
	d, c := s.Rel(s.RwyA, pos)
	if p.Crossed { // cleared: the runway is behind as soon as you move away from it on the other side
		if c*p.CrossSide < 0 && math.Abs(c) > 50 {
			p.Cross, p.Crossed = p.Cross[1:], false
			if len(p.Cross) > 0 {
				rw := e.CrossName(p, p.Cross[0])
				e.Say(p, "hold", rw, "hold short runway %s", rw)
			}
		}
		return
	}
	if math.Abs(c) > 190 || d > 200 || -d > s.Length+200 {
		return
	}
	rw := e.CrossName(p, s)
	if why := e.Runway.stripBusy(p, s); why != "" {
		if e.Once(p, "cross"+rw, config.Taxi.CrossEvery) {
			e.Say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		}
		return
	}
	p.Crossed, p.CrossSide = true, c
	e.Say(p, "hold", rw, "cross runway %s", rw)
}

// StillCrossing: "ready" while a runway is still to be crossed before the holding
// point. Crossing first, line-up next.
func (e *Ground) StillCrossing(p *model.Pilot) bool {
	o := e.Track(p)
	if len(p.Cross) == 0 || o == nil || o.OnRunway(e.F) || p.Hold != nil && o.Pos.Sub(p.Hold.Pos).Len() < config.Taxi.AtHold {
		return false
	}
	s := p.Cross[0]
	rw := e.CrossName(p, s)
	if why := e.Runway.stripBusy(p, s); why != "" && !p.Crossed {
		e.Say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		return true
	}
	if !p.Crossed {
		_, c := s.Rel(s.RwyA, s.Local(e.F.Geo(o.Pos)))
		p.Crossed, p.CrossSide = true, c
	}
	e.Say(p, "hold", rw, "cross runway %s, report ready at the holding point", rw)
	return true
}

// AskCross answers "request cross runway" when the route crosses one.
func (e *Ground) AskCross(p *model.Pilot, rwy string) bool {
	o := e.Track(p)
	if len(p.Cross) == 0 || o == nil || rwy != "" && !strings.EqualFold(p.Cross[0].Runway(rwy), p.Cross[0].RwyA) && p.Cross[0].Runway(rwy) == "" {
		return false
	}
	s := p.Cross[0]
	rw := e.CrossName(p, s)
	if why := e.Runway.stripBusy(p, s); why != "" && !p.Crossed {
		e.Say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		return true
	}
	if !p.Crossed {
		_, c := s.Rel(s.RwyA, s.Local(e.F.Geo(o.Pos)))
		p.Crossed, p.CrossSide = true, c
	}
	e.Say(p, "hold", rw, "cross runway %s", rw)
	return true
}

// AlsoRunway: the instruction last also mentioned runway rwy, to hold short of or
// to cross. Both ends of a runway count as the same.
func (e *Ground) AlsoRunway(last, rwy, main string) bool {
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
