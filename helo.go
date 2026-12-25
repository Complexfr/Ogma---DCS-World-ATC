package main

import "math"

// Hélicoptères : départ sur place et pose directe sur le parking, sans passer
// par la piste.

// heloPad : hélicoptère posé hors de la piste.
func heloPad(f *Airfield, o *Track) bool {
	return o != nil && o.Ground && helo(o.Type) && !o.onRunway(f)
}

func (e *Engine) padInbound(p *Pilot, o *Track) {
	p.Phase, p.Pending, p.Vector, p.via = phInbound, "", false, ""
	v := e.F.Parking.Sub(o.Pos)
	cross := ""
	// Le parking est-il de l'autre côté de la piste ?
	_, a := e.F.Rel(e.F.RwyA, o.Pos)
	_, b := e.F.Rel(e.F.RwyA, e.F.Parking)
	if a*b < 0 && math.Abs(a) > 100 {
		cross = ", cross the runway midfield at 500 feet"
	}
	e.say(p, "join", "", "proceed direct to the apron, heading %s, %s, 500 feet above the field or below%s, %s%s%s%s", e.mag(v.Hdg()), miles(v.Len()), cross, e.windText(), e.qnhText(), e.handoff(p, svcTower, "report short final for the apron"), e.trafficTail(p))
}

func (e *Engine) padLand(p *Pilot) {
	if d := e.F.Parking.Sub(e.track(p).Pos).Len(); d > 3*nm {
		e.say(p, "", "", "continue to the apron, %s, report short final", miles(d))
		return
	}
	p.pad, p.Phase = false, phNew
	e.say(p, "land", "", "%sland on the apron at your own discretion, remain clear of runway %s, report on the ground", e.windText(), p.Rwy)
}
