package tower

import (
	"slices"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// ---- Runway crossing -------------------------------------------------------

// crossText announces the first runway not to be crossed without clearance.
func (e *Ground) crossText(p *model.Pilot, path []geo.Vec) string {
	p.Cross, p.Crossed, p.CrossOn, p.CrossSide = e.F.Crossed(path), false, false, 0
	if len(p.Cross) == 0 {
		return ""
	}
	return ", hold short runway " + p.Cross[0].End
}

// reroute follows a new route: the crossings of the old one no longer count, but a clearance just
// given for the same place still does.
func (e *Ground) reroute(p *model.Pilot, o *traffic.Track, r *geo.TaxiRoute) string {
	var cleared *geo.Crossing
	if len(p.Cross) > 0 && p.Crossed && !p.CrossOn {
		cleared = &p.Cross[0]
	}
	text := e.crossText(p, append([]geo.Vec{o.Pos}, r.Path...))
	if cleared == nil || len(p.Cross) == 0 || p.Cross[0].Strip != cleared.Strip || p.Cross[0].In.Sub(cleared.In).Len() > config.Taxi.CrossNear {
		return text
	}
	p.Crossed = true
	return ""
}

// Crossing clears or refuses the crossing when nearing the runway.
func (e *Ground) Crossing(p *model.Pilot, o *traffic.Track) {
	if len(p.Cross) == 0 || !o.Ground {
		return
	}
	if e.beyond(p, o) {
		p.Cross = nil // reached the holding point: nothing left to cross
		return
	}
	if e.behind(p, o) || p.Crossed == e.nearing(p, o) {
		return // cleared, or too early
	}
	s, rw := p.Cross[0].Strip, p.Cross[0].End
	if why := e.Runway.stripBusy(p, s); why != "" {
		if e.Once(p, "cross"+rw, config.Taxi.CrossEvery) || p.Crossed {
			p.Crossed = false // cleared from far away, before this traffic
			e.Say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		}
		return
	}
	if !p.Crossed {
		p.Crossed = true
		e.Say(p, "hold", rw, "cross runway %s", rw)
	}
}

// nearing: the next crossing of the route is close. The same runway may be crossed again much
// farther on, so being beside it is not enough.
func (e *Ground) nearing(p *model.Pilot, o *traffic.Track) bool {
	return p.CrossOn || o.Pos.Sub(p.Cross[0].In).Len() < config.Taxi.CrossNear
}

// beyond: the aircraft is at the holding point, and not at a runway just before it.
func (e *Ground) beyond(p *model.Pilot, o *traffic.Track) bool {
	if p.CrossOn && !p.Crossed || o.OnRunway(e.F) || p.Hold == nil || p.Hold.Loose {
		return false
	}
	d := o.Pos.Sub(p.Hold.Pos).Len()
	return d < config.Taxi.AtHold && !slices.ContainsFunc(p.Cross, func(c geo.Crossing) bool { return o.Pos.Sub(c.In).Len() <= d })
}

// behind follows the crossing: the aircraft enters the runway, then leaves it, and the next one
// comes. Without a clearance, it must leave on the other side: it may have turned back.
func (e *Ground) behind(p *model.Pilot, o *traffic.Track) bool {
	s := p.Cross[0].Strip
	pos := s.Local(e.F.Geo(o.Pos))
	_, c := s.Rel(s.RwyA, pos)
	if s.Paved(pos, 0) {
		p.CrossOn = true
		return false
	}
	if p.CrossOn && s.Paved(pos, config.Taxi.RunwayLeft) {
		return false // on its edge
	}
	left := p.CrossOn && (p.Crossed || c*p.CrossSide < 0)
	p.CrossOn, p.CrossSide = false, c
	if !left {
		return false
	}
	p.Cross, p.Crossed = p.Cross[1:], false
	if len(p.Cross) > 0 {
		rw := p.Cross[0].End
		e.Say(p, "hold", rw, "hold short runway %s", rw)
	}
	return true
}

// StillCrossing: "ready" while a runway is still to be crossed before the holding
// point. Crossing first, line-up next.
func (e *Ground) StillCrossing(p *model.Pilot) bool {
	o := e.Track(p)
	if len(p.Cross) == 0 || o == nil || o.OnRunway(e.F) || e.beyond(p, o) {
		return false
	}
	e.cross(p, ", report ready at the holding point")
	return true
}

// Across: the aircraft is cleared to cross the runway in use, to reach its other side.
func (e *Ground) Across(p *model.Pilot) bool {
	return p.Crossed && len(p.Cross) > 0 && p.Cross[0].Strip == e.F
}

// OnRoute tells whether a runway is still to be crossed on the route of the pilot.
func (e *Ground) OnRoute(p *model.Pilot, rwy string) bool {
	return rwy != "" && slices.ContainsFunc(p.Cross, func(c geo.Crossing) bool { return c.Strip.Runway(rwy) != "" })
}

// AskCross answers "request cross runway" when the route crosses one. Without a request, the
// pilot may be repeating the clearance of the crossing before: the next one waits for its turn.
func (e *Ground) AskCross(p *model.Pilot, rwy string, request bool) bool {
	o := e.Track(p)
	if len(p.Cross) == 0 || o == nil || rwy != "" && p.Cross[0].Strip.Runway(rwy) == "" {
		return false
	}
	if rw := p.Cross[0].End; !request && !p.Crossed && !e.nearing(p, o) {
		e.Say(p, "hold", rw, "hold short runway %s", rw)
		return true
	}
	e.cross(p, "")
	return true
}

// cross clears the next crossing at the request of the pilot, or tells why not.
func (e *Ground) cross(p *model.Pilot, then string) {
	s, rw := p.Cross[0].Strip, p.Cross[0].End
	if why := e.Runway.stripBusy(p, s); why != "" && !p.Crossed {
		e.Say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		return
	}
	p.Crossed = true
	e.Say(p, "hold", rw, "cross runway %s%s", rw, then)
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
