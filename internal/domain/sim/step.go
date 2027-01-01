package sim

import (
	"math"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
)

// Step flies dt seconds, following what ATC told the pilot.
func (s *Sim) Step(dt float64, p *model.Pilot) {
	if s.Ship != nil {
		s.boat(dt)
		s.traffic(dt)
		return
	}
	s.Own.FixedHdg = -1
	if p == nil {
		s.via, s.fix = "", false
	} else {
		s.obey(p)
	}
	s.reached(s.Own.step(dt), p)
	s.traffic(dt)
}

// obey changes the route when the pilot has a new instruction.
func (s *Sim) obey(p *model.Pilot) {
	o, prev, via, fix := s.Own, s.phase, s.via, s.fix
	s.phase, s.kind, s.via, s.fix = p.Phase, p.Kind, p.Via, p.IFR.Fix
	if p.Rwy != "" {
		s.R = p.Rwy
	}
	changed := s.phase != prev || s.via != via
	switch {
	case s.fix && !fix:
		s.instrumentFinal(p)
	case p.IFR.Est:
	case s.phase == model.PhInbound && p.Vector && p.VecHdg >= 0:
		o.FixedHdg, o.targetAlt, o.targetSpd = p.VecHdg, float64(p.VecAlt)-s.F.ElevFt, 250
	case changed:
		s.newRoute(p, prev)
	}
	// Cleared for take-off before the end of taxi: line up on getting there.
	if s.phase == model.PhTakeoff && o.Gnd && !changed && len(o.Q) == 0 && s.offRunway(p.Rwy) {
		s.lineupPath(o, p.Rwy)
	}
	s.adjustFinal(p, prev)
}

// adjustFinal starts the go-around ordered on final, and holds the glide path.
func (s *Sim) adjustFinal(p *model.Pilot, prev string) {
	o := s.Own
	if s.phase == model.PhPattern && prev == model.PhCleared && !o.Gnd {
		if d, c := s.F.Rel(s.R, o.Pos); d < 2*geo.Nm && math.Abs(c) < 0.4*geo.Nm {
			s.climbOut(o)
		}
	}
	if p.IFR.App != "" && !p.IFR.Fix && !p.Vector && !o.Gnd && len(o.Q) > 0 { // 3 degree glide path
		d, _ := s.F.Rel(s.R, o.Pos)
		o.Q[0].Alt = math.Max(40, math.Min(o.Alt, d/geo.Nm*geo.GlideFt+50))
	}
}

// offRunway tells whether the aircraft is beside the axis of the runway.
func (s *Sim) offRunway(rwy string) bool {
	_, c := s.F.Rel(rwy, s.Own.Pos)
	return math.Abs(c) > 30
}

// threshold is the end of an approach: a few feet above the start of the runway.
func (s *Sim) threshold(rwy string) Wp {
	return Wp{s.F.From(rwy, 0.05*geo.Nm, 0), 40, 135, "seuil"}
}

// instrumentFinal: final course, then a 3 degree glide path.
func (s *Sim) instrumentFinal(p *model.Pilot) {
	o, f, rwy := s.Own, s.F, p.Rwy
	d, _ := f.Rel(rwy, o.Pos)
	o.Q = []Wp{{f.From(rwy, geo.Clamp(d-2.5*geo.Nm, 6.5*geo.Nm, 10*geo.Nm), 0), float64(p.VecAlt) - f.ElevFt, 200, ""}}
	for _, m := range []float64{5, 3, 1} {
		o.Q = append(o.Q, Wp{f.From(rwy, m*geo.Nm, 0), 2000, 150, ""})
	}
	o.Q = append(o.Q, s.threshold(rwy))
	p.VecHdg = 0
}

// newRoute gives the aircraft its route when the phase of the flight changes.
func (s *Sim) newRoute(p *model.Pilot, prev string) {
	o := s.Own
	switch {
	case s.phase == model.PhTaxi:
		s.taxiPath(o, p.Rwy, p)
	case s.phase == model.PhLineup && o.Gnd:
		if prev != model.PhTakeoff && s.offRunway(p.Rwy) {
			s.lineupPath(o, p.Rwy)
		}
	case s.phase == model.PhTakeoff && o.Gnd:
		s.departNow(p)
	case s.phase == model.PhNew && o.Gnd && prev == model.PhRollout:
		s.parkingRoute(p)
	case prev == model.PhInbound && p.VecHdg > 0:
		s.vectoredFinal(p)
	case s.phase == model.PhInbound && !o.Gnd:
		s.arrivalRoute(p)
	}
}

// departNow takes off, or lines up first. An aircraft still taxiing finishes its route.
func (s *Sim) departNow(p *model.Pilot) {
	o := s.Own
	if len(o.Q) > 0 {
		return
	}
	if s.offRunway(p.Rwy) {
		s.lineupPath(o, p.Rwy)
	} else {
		s.takeoff(o, p.Rwy, p.Circuits)
	}
}

// vectoredFinal joins the final after radar vectors.
func (s *Sim) vectoredFinal(p *model.Pilot) {
	o, f, rwy := s.Own, s.F, p.Rwy
	if (s.phase == model.PhPattern || s.phase == model.PhCleared) && !p.Vector && p.VecStage == 0 {
		return // already following its arrival path
	}
	d, _ := f.Rel(rwy, o.Pos)
	o.Q = []Wp{{f.From(rwy, math.Max(d-3*geo.Nm, 5*geo.Nm), 0), 2000, 200, ""}, {f.From(rwy, 3*geo.Nm, 0), 1000, 160, ""}, s.threshold(rwy)}
	p.VecHdg = 0
}

// arrivalRoute goes to the reporting point, to the overhead break, straight in or into
// the pattern.
func (s *Sim) arrivalRoute(p *model.Pilot) {
	o, f := s.Own, s.F
	k := float64(f.PatternSide(s.R))
	d, c := f.Rel(s.R, o.Pos)
	o.Q = nil
	if pt := f.Point(s.via); pt != nil {
		o.Q = []Wp{{pt.Pos, 1500, 250, "hold"}}
	} else if p.Overhead {
		o.Q = []Wp{{f.From(s.R, 5*geo.Nm, 0), 1500, 300, ""}, {f.From(s.R, -f.Length/2, 0), 1500, 300, ""}, {f.From(s.R, -f.Length, 1.6*geo.Nm*k), 1500, 220, ""}}
		s.approach(o, s.R, true)
	} else if d > 2*geo.Nm && math.Abs(c) < 0.6*d {
		o.Q = []Wp{{f.From(s.R, math.Max(3.5*geo.Nm, math.Min(d*0.6, 6*geo.Nm)), 0), 1100, 180, ""}, s.threshold(s.R)}
	} else if d > 1*geo.Nm {
		o.Q = []Wp{{f.From(s.R, 3*geo.Nm, math.Copysign(1.5*geo.Nm, c)), 1300, 180, ""}, {f.From(s.R, 2.3*geo.Nm, 0), 750, 150, ""}, s.threshold(s.R)}
	} else {
		o.Q = []Wp{{f.From(s.R, -f.Length-0.5*geo.Nm, 1.6*geo.Nm*k), 1500, 220, ""}}
		s.approach(o, s.R, true)
	}
}

// parkingRoute taxies to the stand after landing.
func (s *Sim) parkingRoute(p *model.Pilot) {
	o, to := s.Own, s.F.Parking
	if p.Stand != nil {
		to = *p.Stand
	}
	if r := s.F.RouteTo(o.Pos, to); r != nil {
		for _, v := range r.Path {
			o.Q = append(o.Q, Wp{v, 0, 20, ""})
		}
	}
	o.Q = append(o.Q, Wp{to, 0, 20, ""})
}

// reached goes on when the aircraft gets to a tagged point of its route.
func (s *Sim) reached(tag string, p *model.Pilot) {
	o := s.Own
	switch tag {
	case "hold": // airborne holding
		c := o.Pos
		o.Q = []Wp{{c.Add(geo.Vec{X: -2 * geo.Nm, Y: 0}), o.Alt, 230, ""}, {c.Add(geo.Vec{X: -2 * geo.Nm, Y: 2 * geo.Nm}), o.Alt, 230, ""}, {c.Add(geo.Vec{X: 0, Y: 2 * geo.Nm}), o.Alt, 230, ""}, {c, o.Alt, 230, "hold"}}
	case "aligne":
		if s.phase == model.PhTakeoff && p != nil { // nil: new session during the line-up
			s.takeoff(o, p.Rwy, p.Circuits)
		}
	case "rotation":
		o.Gnd = false
	case "seuil":
		s.overThreshold(o)
	case "touche":
		o.Gnd, o.Alt = true, 0
	}
}

// overThreshold lands, touches and goes, or goes around.
func (s *Sim) overThreshold(o *simAC) {
	f, kind := s.F, s.kind
	if s.phase != model.PhCleared {
		kind = ""
	}
	switch kind {
	case "stop":
		hp := f.HoldPos(f.Other(s.R))
		al, c := f.Rel(s.R, hp)
		o.Q = []Wp{{f.From(s.R, -math.Min(500, f.Length*0.3), 0), 0, 120, "touche"}, {f.From(s.R, -math.Min(1300, f.Length-80), 0), 0, 30, ""}, {f.From(s.R, al, 0), 0, 25, ""}, {hp, 0, 12, ""}, {f.From(s.R, al, math.Copysign(220, c)), 0, 15, "libre"}}
	case "tg":
		o.Q = []Wp{{f.From(s.R, -500, 0), 0, 130, "touche"}, {f.From(s.R, -1500, 0), 0, 145, "rotation"}}
		s.pattern(o)
	default:
		s.climbOut(o)
	}
}
