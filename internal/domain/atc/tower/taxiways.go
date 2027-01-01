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

// crossText announces the first runway not to be crossed without clearance.
func (e *Ground) crossText(p *model.Pilot, path []geo.Vec) string {
	p.Cross, p.Crossed, p.CrossOn = e.F.Crossed(path), false, false
	if len(p.Cross) == 0 {
		return ""
	}
	return ", hold short runway " + p.Cross[0].End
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
	s, rw := p.Cross[0].Strip, p.Cross[0].End
	pos := s.Local(e.F.Geo(o.Pos))
	d, c := s.Rel(s.RwyA, pos)
	if p.Crossed {
		e.behind(p, s, c)
		return
	}
	if math.Abs(c) > 190 || d > 200 || -d > s.Length+200 {
		return
	}
	if why := e.Runway.stripBusy(p, s); why != "" {
		if e.Once(p, "cross"+rw, config.Taxi.CrossEvery) {
			e.Say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		}
		return
	}
	p.Crossed, p.CrossSide = true, c
	e.Say(p, "hold", rw, "cross runway %s", rw)
}

// behind follows a cleared crossing, c metres beside the centreline: the runway is behind as soon
// as the aircraft moves away from it. Then comes the next one.
func (e *Ground) behind(p *model.Pilot, s *geo.Airfield, c float64) {
	p.CrossOn = p.CrossOn || c*p.CrossSide < 0 || math.Abs(c) < s.HalfWidth()
	if !p.CrossOn || math.Abs(c) <= 50 {
		return
	}
	p.Cross, p.Crossed, p.CrossOn = p.Cross[1:], false, false
	if len(p.Cross) > 0 {
		rw := p.Cross[0].End
		e.Say(p, "hold", rw, "hold short runway %s", rw)
	}
}

// StillCrossing: "ready" while a runway is still to be crossed before the holding
// point. Crossing first, line-up next.
func (e *Ground) StillCrossing(p *model.Pilot) bool {
	o := e.Track(p)
	if len(p.Cross) == 0 || o == nil || o.OnRunway(e.F) || p.Hold != nil && o.Pos.Sub(p.Hold.Pos).Len() < config.Taxi.AtHold {
		return false
	}
	s, rw := p.Cross[0].Strip, p.Cross[0].End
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
	if len(p.Cross) == 0 || o == nil || rwy != "" && !strings.EqualFold(p.Cross[0].Strip.Runway(rwy), p.Cross[0].Strip.RwyA) && p.Cross[0].Strip.Runway(rwy) == "" {
		return false
	}
	s, rw := p.Cross[0].Strip, p.Cross[0].End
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
