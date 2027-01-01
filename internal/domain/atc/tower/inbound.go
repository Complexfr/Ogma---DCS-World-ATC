package tower

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Inbound answers an aircraft that comes to land: entry point, then way to join.
func (e *Vectors) Inbound(p *model.Pilot, q nlu.Parsed) {
	o := e.Track(p)
	p.StopIFR(true)
	p.CircleTo = ""
	if o != nil && o.Ground {
		e.Say(p, "", "", "you appear to be on the ground, say your request")
		return
	}
	e.SetArr(p, q)
	if p.Pad = o != nil && o.Kind().Helicopter && q.Runway == "" && !q.Circuits && !p.Overhead; p.Pad {
		e.padInbound(p, o)
		return
	}
	if q.Circuits {
		p.Circuits, p.Kind = true, "tg"
	}
	p.Phase, p.Pending, p.Vector = model.PhInbound, "", false
	e.VfrNotice(p, true)
	info := e.arrivalInfo(p, o)
	if o != nil && e.enterVia(p, q, o, info) {
		return
	}
	e.joinPattern(p, q, o, info)
}

// arrivalInfo gives the wind, the pressure and, once, the transition level.
func (e *Vectors) arrivalInfo(p *model.Pilot, o *traffic.Track) string {
	info := e.WindText() + e.QnhText()
	if o != nil && o.AltFt > float64(e.Ta()) && e.TlText() != "" && e.Once(p, "tldown", config.Enroute.TransitionEvery) {
		info += e.TlText() + ", "
	}
	return info
}

// enterVia sends an aircraft to an entry point of the zone. False if it needs none.
func (e *Vectors) enterVia(p *model.Pilot, q nlu.Parsed, o *traffic.Track, info string) bool {
	was := p.Via
	p.Via = ""
	pt := e.entry(p.Rwy, q.Point, o)
	if pt == nil || strings.Contains(q.Norm, "straightin") {
		return false
	}
	p.Via, p.ViaAt = pt.Key, time.Time{}
	if was == pt.Key {
		e.Say(p, "join", p.Rwy, "roger, proceed to %s, report point %s", e.ToPoint(o, pt), pt.Name)
		return true
	}
	e.Say(p, "join", p.Rwy, "runway %s, %senter the control zone via %s, %d feet or below, report point %s%s", p.Rwy, info, e.ToPoint(o, pt), e.F.MaxFt, pt.Name, e.TrafficTail(p))
	return true
}

// joinPattern brings an aircraft to the traffic pattern, or closer to the airfield first.
func (e *Vectors) joinPattern(p *model.Pilot, q nlu.Parsed, o *traffic.Track, info string) {
	dist := q.Dist * geo.Nm
	if o != nil {
		dist = o.Pos.Sub(e.F.Center()).Len()
	}
	if dist > config.Circuit.Area {
		hdg := ""
		if o != nil {
			hdg = "proceed heading " + e.Mag(e.F.Center().Sub(o.Pos).Hdg()) + ", "
		}
		e.Say(p, "join", p.Rwy, "roger, runway %s, %s%sreport 10 miles", p.Rwy, info, hdg)
		return
	}
	if p.Overhead {
		e.Say(p, "join", p.Rwy, "overhead approach approved runway %s, %s%d feet, %s%s", p.Rwy, info, e.F.CircuitFt, e.Handoff(p, station.Tower, "report 5 mile initial"), e.TrafficTail(p))
		return
	}
	zone := ""
	if dist > config.Circuit.JoinFrom {
		zone = fmt.Sprintf("enter the control zone %d feet or below, ", e.F.MaxFt)
	}
	join, rep := e.joinLeg(p, o)
	e.Say(p, "join", p.Rwy, "%s%s runway %s, %s%s%s", zone, join, p.Rwy, info, e.Handoff(p, station.Tower, rep), e.TrafficTail(p))
}

// joinLeg picks the leg of the pattern to join from where the aircraft is, and the next
// report.
func (e *Vectors) joinLeg(p *model.Pilot, o *traffic.Track) (join, report string) {
	down := e.joinDownwind(p, o)
	if o == nil {
		return down, "report downwind"
	}
	d, c := e.F.Rel(p.Rwy, o.Pos)
	s, wrong := e.sideFrom(p, c)
	switch {
	case d > config.Circuit.StraightIn && math.Abs(c) < 0.6*d:
		return "straight-in approach", "report 3 mile final"
	case wrong:
		return down, "report downwind"
	case d > config.Circuit.BaseJoin:
		return "join " + geo.SideWord(s) + " base", "report base"
	}
	return down, "report downwind"
}

// joinDownwind tells how to join downwind, on the side of the circuit.
func (e *Vectors) joinDownwind(p *model.Pilot, o *traffic.Track) string {
	c := 0.0
	if o != nil {
		_, c = e.F.Rel(p.Rwy, o.Pos)
	}
	s, wrong := e.sideFrom(p, c)
	if wrong {
		return "cross overhead, join " + geo.SideWord(s) + " downwind"
	}
	return "join " + geo.SideWord(s) + " downwind"
}

// sideFrom gives the side of the circuit for an aircraft beside the runway, and whether it comes
// from the wrong one.
func (e *Vectors) sideFrom(p *model.Pilot, c float64) (side int, wrong bool) {
	side = e.F.PatternSide(p.Rwy)
	if math.Abs(c) <= config.Circuit.Abeam {
		return side, false
	}
	if float64(side)*c < 0 && !e.F.CircuitBoth(p.Rwy) {
		return side, true
	}
	return int(math.Copysign(1, c)), false
}
