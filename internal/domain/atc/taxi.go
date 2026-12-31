package atc

import (
	"fmt"
	"math"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// ---- Controller side -----------------------------------------------------

func (e *Engine) HoldPos(p *Pilot, rwy string) geo.Vec {
	if p.Hold != nil && p.HoldRwy == rwy {
		return p.Hold.Pos
	}
	return e.F.HoldPos(rwy)
}

// taxiRoute picks the holding point from the position and writes the instruction.
func (e *Engine) taxiRoute(p *Pilot) string {
	p.Hold, p.HoldRwy, p.Cross = nil, p.Rwy, nil
	o := e.track(p)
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
	if r.Lost > geo.Backtrack {
		s += ", expect backtrack"
	}
	return s + e.crossText(p, append([]geo.Vec{o.Pos}, r.Path...))
}

// parkRoute writes the return to the starting spot, or to the apron.
func (e *Engine) parkRoute(p *Pilot) string {
	o := e.track(p)
	if o == nil {
		return ""
	}
	to := e.F.Parking
	if p.Stand != nil {
		to = *p.Stand
	}
	p.Cross = nil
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

// direct guides a pilot lost on the ground step by step.
func (e *Engine) direct(p *Pilot) {
	o := e.track(p)
	if o == nil || !o.Ground {
		e.say(p, "", "", "unable, I do not have you on the ground")
		return
	}
	var r *geo.TaxiRoute
	goal := "parking"
	if p.Phase == PhTaxi || p.Phase == PhHold {
		r, goal = e.F.Route(o.Pos, p.dep(e)), "holding point runway "+p.dep(e)
	} else if p.Phase == PhStart || p.Phase == PhNew && !p.Landed {
		e.say(p, "", "", "request taxi first")
		return
	} else {
		to := e.F.Parking
		if p.Stand != nil {
			to = *p.Stand
		}
		r = e.F.RouteTo(o.Pos, to)
	}
	if r == nil || r.Loose {
		to := e.HoldPos(p, p.dep(e))
		if goal == "parking" {
			to = e.F.Parking
		}
		v := to.Sub(o.Pos)
		if v.Len() < 75 {
			e.say(p, "", "", "you are at the %s", goal)
			return
		}
		e.say(p, "", "", "%s is %d metres away, heading %s", goal, phrase.Round(v.Len(), 50), e.Mag(v.Hdg()))
		return
	}
	e.say(p, "", "", "%s", e.stepText(o, r, goal))
}

// stepText describes the next manoeuvre of a ground route.
func (e *Engine) stepText(o *traffic.Track, r *geo.TaxiRoute, goal string) string {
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

// strayed warns a pilot who is moving away from the route given.
func (e *Engine) strayed(p *Pilot, o *traffic.Track) {
	if p.Hold == nil || p.Hold.Loose || p.Phase != PhTaxi || !o.Ground || o.GS < 8 || o.OnRunway(e.F) || e.Now().Sub(p.LastAt) < 20*time.Second {
		return
	}
	off := math.Inf(1)
	for i := 1; i < len(p.Hold.Path); i++ {
		_, d := geo.Project(p.Hold.Path[i-1], p.Hold.Path[i], o.Pos)
		off = math.Min(off, d)
	}
	if off < 200 {
		p.strayAt = time.Time{}
		return
	}
	if p.strayAt.IsZero() {
		p.strayAt = e.Now()
	}
	if e.Now().Sub(p.strayAt) < 8*time.Second || !e.Once(p, "stray", 90*time.Second) {
		return
	}
	if r := e.F.Route(o.Pos, p.Rwy); r != nil && !r.Loose {
		p.Hold = r
		e.say(p, "taxi", p.Rwy, "you are off your taxi route, %s", e.stepText(o, r, "holding point runway "+p.Rwy))
	}
}
