package tower

import (
	"fmt"
	"math"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// TaxiRoute picks the holding point from the position and writes the instruction.
func (e *Ground) TaxiRoute(p *model.Pilot) string {
	p.Hold, p.HoldRwy, p.Cross = nil, p.Rwy, nil
	o := e.Track(p)
	if o == nil || o.OnRunway(e.F) {
		return e.F.HoldText(p.Rwy)
	}
	if p.Stand == nil {
		s := o.Pos
		p.Stand = &s
	}
	r := e.F.Route(o.Pos, p.Rwy)
	if r == nil {
		return e.F.HoldText(p.Rwy)
	}
	p.Hold = r
	s := r.HoldText(p.Rwy)
	if len(r.Via) > 0 {
		s += ", via " + geo.List(r.Via)
	}
	if r.Lost > config.Taxi.Backtrack {
		s += ", expect backtrack"
	}
	return s + e.crossText(p, append([]geo.Vec{o.Pos}, r.Path...))
}

// ParkRoute writes the return to the starting spot, or to the apron.
func (e *Ground) ParkRoute(p *model.Pilot) string {
	o := e.Track(p)
	if o == nil {
		return ""
	}
	to := e.F.Parking
	if p.Stand != nil {
		to = *p.Stand
	}
	p.Hold, p.Cross = nil, nil // the holding point of the departure no longer counts
	r := e.F.RouteTo(o.Pos, to)
	if r == nil {
		return ""
	}
	via := ""
	if len(r.Via) > 0 {
		via = " via " + geo.List(r.Via)
	}
	if o.OnRunway(e.F) {
		return via
	}
	return via + e.crossText(p, append([]geo.Vec{o.Pos}, r.Path...))
}

// Direct guides a pilot lost on the ground step by step.
func (e *Ground) Direct(p *model.Pilot) {
	o := e.Track(p)
	if o == nil || !o.Ground {
		e.Say(p, "", "", "unable, I do not have you on the ground")
		return
	}
	var r *geo.TaxiRoute
	goal := "parking"
	if p.Phase == model.PhTaxi || p.Phase == model.PhHold {
		r, goal = e.F.Route(o.Pos, e.Dep(p)), "holding point runway "+e.Dep(p)
	} else if p.Phase == model.PhStart || p.Phase == model.PhNew && !p.Landed {
		e.Say(p, "", "", "request taxi first")
		return
	} else {
		to := e.F.Parking
		if p.Stand != nil {
			to = *p.Stand
		}
		r = e.F.RouteTo(o.Pos, to)
	}
	if r == nil || r.Loose {
		to := e.HoldPos(p, e.Dep(p))
		if goal == "parking" {
			to = e.F.Parking
		}
		v := to.Sub(o.Pos)
		if v.Len() < 75 {
			e.Say(p, "", "", "you are at the %s", goal)
			return
		}
		e.Say(p, "", "", "%s is %d metres away, heading %s", goal, phrase.Round(v.Len(), 50), e.Mag(v.Hdg()))
		return
	}
	if goal == "parking" {
		p.Hold = nil
	} else {
		p.Hold, p.HoldRwy = r, e.Dep(p)
	}
	e.Say(p, "", "", "%s%s", e.stepText(o, r, goal), e.reroute(p, o, r))
}

// stepText describes the next manoeuvre of a ground route.
func (e *Ground) stepText(o *traffic.Track, r *geo.TaxiRoute, goal string) string {
	total := r.Path[0].Sub(o.Pos).Len()
	for i := 1; i < len(r.Path); i++ {
		total += r.Path[i].Sub(r.Path[i-1]).Len()
	}
	if total < 60 {
		return "you are at the " + goal
	}
	turn := func(from, to float64) string {
		switch a := geo.AngDiff(to, from); {
		case math.Abs(a) > 150:
			return "turn around"
		case a > 25:
			return "turn right"
		case a < -25:
			return "turn left"
		}
		return "continue"
	}
	on := func(n string) string {
		if n == "" {
			return ""
		}
		return " on " + n
	}
	i := 1
	for i < len(r.Path)-1 && r.Path[i].Sub(o.Pos).Len() < 30 {
		i++
	}
	hdg := r.Path[i].Sub(o.Pos).Hdg()
	s := ""
	if o.GS > 3 { // when stopped, the aircraft's heading is not known
		s = turn(o.Trk, hdg) + on(r.Legs[i-1].Name)
	} else {
		s = "taxi heading " + e.Mag(hdg) + on(r.Legs[i-1].Name)
	}
	d := r.Path[i].Sub(o.Pos).Len()
	for ; i < len(r.Path)-1; i++ {
		a, b := r.Path[i].Sub(r.Path[i-1]).Hdg(), r.Path[i+1].Sub(r.Path[i]).Hdg()
		if t := turn(a, b); t != "continue" || r.Legs[i].Name != r.Legs[i-1].Name && r.Legs[i].Name != "" {
			return fmt.Sprintf("%s, in %d metres %s%s", s, max(50, phrase.Round(d, 50)), t, on(r.Legs[i].Name))
		}
		d += r.Path[i+1].Sub(r.Path[i]).Len()
	}
	return fmt.Sprintf("%s, %s in %d metres", s, goal, max(50, phrase.Round(d, 50)))
}

// Strayed warns a pilot who is moving away from the route given.
func (e *Ground) Strayed(p *model.Pilot, o *traffic.Track) {
	if p.Hold == nil || p.Hold.Loose || p.Phase != model.PhTaxi || !o.Ground || o.GS < 8 || o.OnRunway(e.F) || e.Now().Sub(p.LastAt) < config.Taxi.AfterTalk {
		return
	}
	off := math.Inf(1)
	for i := 1; i < len(p.Hold.Path); i++ {
		_, d := geo.Project(p.Hold.Path[i-1], p.Hold.Path[i], o.Pos)
		off = math.Min(off, d)
	}
	if off < 200 {
		p.StrayAt = time.Time{}
		return
	}
	if p.StrayAt.IsZero() {
		p.StrayAt = e.Now()
	}
	if e.Now().Sub(p.StrayAt) < config.Taxi.StrayAfter || !e.Once(p, "stray", config.Taxi.StrayEvery) {
		return
	}
	if r := e.F.Route(o.Pos, p.Rwy); r != nil && !r.Loose {
		p.Hold = r
		e.Say(p, "taxi", p.Rwy, "you are off your taxi route, %s%s", e.stepText(o, r, "holding point runway "+p.Rwy), e.reroute(p, o, r))
	}
}
