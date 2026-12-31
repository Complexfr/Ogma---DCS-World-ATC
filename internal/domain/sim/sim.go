// Package sim flies simple aircraft, to try Ogma without DCS.
package sim

import (
	"math"
	"math/rand"
	"slices"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Simulator: an aircraft that obeys ATC and scripted traffic, to train and test
// without starting DCS.

type Wp struct {
	P        geo.Vec
	Alt, Spd float64 // feet above the airfield, knots
	Tag      string
}

type simAC struct {
	ID, Typ   string
	Pos       geo.Vec
	Hdg       float64
	Spd, Alt  float64
	Q         []Wp
	Gnd       bool
	Wait      float64
	Loop      bool
	FixedHdg  float64
	targetAlt float64
	targetSpd float64
	homing    bool
	Side      string
}

func (s *simAC) step(dt float64) (reached string) {
	if s.Wait > 0 {
		s.Wait -= dt
		s.Spd = 0
		return ""
	}
	want, alt, spd := s.Hdg, s.Alt, 0.0
	if s.FixedHdg >= 0 && s.targetSpd > 0 {
		want, alt, spd = s.FixedHdg, s.targetAlt, s.targetSpd
	} else if len(s.Q) > 0 {
		w := s.Q[0]
		v := w.P.Sub(s.Pos)
		want, alt, spd = v.Hdg(), w.Alt, w.Spd
		r := math.Max(12, s.Spd*geo.Kt*dt*1.2)
		if !s.Gnd {
			r = math.Max(r, s.Spd*geo.Kt*7)
			if w.Tag == "seuil" || w.Tag == "touche" {
				r = math.Max(60, s.Spd*geo.Kt*dt*1.2)
			}
		}
		if v.Len() < r {
			reached = w.Tag
			s.Q = s.Q[1:]
		}
	}
	rate, acc := 6.0, 6.0
	if s.Gnd {
		rate, acc = 60, 8
	}
	s.Hdg = geo.Norm360(s.Hdg + geo.Clamp(geo.AngDiff(want, s.Hdg), -rate*dt, rate*dt))
	s.Spd += geo.Clamp(spd-s.Spd, -acc*dt, acc*dt)
	vs := 2200.0 / 60
	s.Alt += geo.Clamp(alt-s.Alt, -vs*dt, vs*dt)
	s.Pos = s.Pos.Add(geo.DirVec(s.Hdg).Mul(s.Spd * geo.Kt * dt))
	return
}

func (s *simAC) Obs(f *geo.Airfield) traffic.Obs {
	lat, lon := f.Geo(s.Pos)
	agl := s.Alt * geo.Ft
	return traffic.Obs{ID: s.ID, Type: s.Typ, Lat: lat, Lon: lon, AltM: (f.ElevFt+s.Alt)*geo.Ft + 2, AGLm: agl + 2}
}

type Sim struct {
	F     *geo.Airfield
	R     string // runway followed by your aircraft
	Own   *simAC
	NPC   []*simAC
	phase string
	kind  string
	ga    bool
	via   string
	fix   bool
	Ship  *simAC // carrier, if there is one
	CV    *model.Boat
	leg   int
	Side  string
	Land  []*simAC // vehicles, for the forward air controller
	hitAt time.Time
}

func New(f *geo.Airfield) *Sim { s := &Sim{F: f, R: f.ArrCalm}; s.Place("parking"); return s }

// Place puts the simulated aircraft back at a starting point.
func (s *Sim) Place(where string) {
	f := s.F
	o := &simAC{ID: "sim", Typ: "FA-18C_hornet", FixedHdg: -1}
	r := f.ArrCalm
	s.R, s.Ship, s.leg = r, nil, 0
	k := float64(f.PatternSide(r))
	switch where {
	case "boat":
		s.Ship = &simAC{ID: "bateau", Typ: "CVN_73", Pos: f.Center().Add(geo.DirVec(270).Mul(45 * geo.Nm)), Hdg: 300, Spd: 25, FixedHdg: -1}
		o.Pos, o.Alt, o.Spd = s.Ship.Pos.Add(geo.DirVec(160).Mul(32*geo.Nm)), 8000, 300
		o.Q = []Wp{{o.Pos.Add(geo.DirVec(340).Mul(3 * geo.Nm)), 8000, 300, "hold"}}
	case "inbound":
		o.Pos, o.Alt, o.Spd = f.From(r, 12*geo.Nm, -7*geo.Nm*k), 1500, 250
		o.Q = []Wp{{f.From(r, 5*geo.Nm, -4*geo.Nm*k), 1500, 250, "hold"}}
	case "far":
		o.Pos, o.Alt, o.Spd = f.From(r, 13*geo.Nm, 9*geo.Nm*k), 4000, 280
		o.Q = []Wp{{f.From(r, 6*geo.Nm, 7*geo.Nm*k), 4000, 250, "hold"}}
	case "downwind":
		o.Pos, o.Alt, o.Spd = f.From(r, -f.Length-0.5*geo.Nm, 1.6*geo.Nm*k), 1500, 200
		o.Q = []Wp{{f.From(r, 0, 1.6*geo.Nm*k), 1500, 200, ""}}
		s.approach(o, r, false)
	case "hold":
		o.Pos, o.Gnd = f.HoldPos(f.DepCalm), true
	default:
		o.Pos, o.Gnd = f.Parking, true
	}
	if len(o.Q) > 0 {
		o.Hdg = o.Q[0].P.Sub(o.Pos).Hdg()
	} else {
		o.Hdg = f.Course + 90
	}
	s.Own, s.phase, s.ga = o, "", false
}

func (s *Sim) approach(o *simAC, r string, full bool) {
	f := s.F
	side := 1.6 * geo.Nm * float64(f.PatternSide(r))
	if full {
		o.Q = append(o.Q, Wp{f.From(r, 0, side), 1500, 200, ""})
	}
	o.Q = append(o.Q, Wp{f.From(r, 2.6*geo.Nm, side), 1300, 180, ""}, Wp{f.From(r, 2.6*geo.Nm, side/4), 900, 150, ""}, Wp{f.From(r, 1.8*geo.Nm, 0), 600, 140, ""}, Wp{f.From(r, 0.05*geo.Nm, 0), 40, 135, "seuil"})
}

func (s *Sim) taxiPath(o *simAC, rwy string, p *model.Pilot) {
	f := s.F
	if p != nil && p.Hold != nil && p.HoldRwy == rwy {
		o.Q = nil
		for i, v := range p.Hold.Path {
			w := Wp{v, 0, 25, ""}
			if i == len(p.Hold.Path)-1 {
				w.Spd, w.Tag = 15, "arret"
			}
			o.Q = append(o.Q, w)
		}
		return
	}
	hp := f.HoldPos(rwy)
	along, c := f.Rel(f.RwyA, hp)
	o.Q = []Wp{{f.From(f.RwyA, along, math.Copysign(220, c)), 0, 25, ""}, {hp, 0, 15, "arret"}}
}

// lineupPath goes to the take-off threshold, backtracking the runway if needed.
func (s *Sim) lineupPath(o *simAC, rwy string) {
	f := s.F
	d, _ := f.Rel(rwy, o.Pos)
	start := f.From(rwy, -60, 0)
	if -d < 600 {
		start = f.From(rwy, math.Min(d, -60), 0)
	}
	o.Q = []Wp{{f.From(rwy, d, 0), 0, 12, ""}, {start, 0, 35, "aligne"}}
}

func (s *Sim) Step(dt float64, p *model.Pilot) {
	o, f := s.Own, s.F
	if s.Ship != nil {
		s.boat(dt)
		s.traffic(dt)
		return
	}
	prev := s.phase
	if p != nil {
		s.phase = p.Phase
		s.kind = p.Kind
	}
	changed := s.phase != prev
	rwy := ""
	if p != nil {
		rwy = p.Rwy
	}
	if rwy != "" {
		s.R = rwy
	}
	k := float64(f.PatternSide(s.R))
	via := ""
	if p != nil {
		via = p.Via
	}
	changed = changed || via != s.via
	s.via = via
	o.FixedHdg = -1
	fixed := p != nil && p.IFR.Fix && !s.fix
	s.fix = p != nil && p.IFR.Fix
	switch {
	case p == nil:
	case fixed: // final course, then a 3 degree glide path
		d, _ := f.Rel(rwy, o.Pos)
		o.Q = []Wp{{f.From(rwy, geo.Clamp(d-2.5*geo.Nm, 6.5*geo.Nm, 10*geo.Nm), 0), float64(p.VecAlt) - f.ElevFt, 200, ""}}
		for _, m := range []float64{5, 3, 1} {
			o.Q = append(o.Q, Wp{f.From(rwy, m*geo.Nm, 0), 2000, 150, ""})
		}
		o.Q = append(o.Q, Wp{f.From(rwy, 0.05*geo.Nm, 0), 40, 135, "seuil"})
		p.VecHdg = 0
	case p.IFR.Est:
	case changed && s.phase == model.PhTaxi:
		s.taxiPath(o, rwy, p)
	case changed && s.phase == model.PhLineup && o.Gnd:
		if prev != model.PhTakeoff && math.Abs(second(f.Rel(rwy, o.Pos))) > 30 {
			s.lineupPath(o, rwy)
		}
	case changed && s.phase == model.PhTakeoff && o.Gnd:
		if len(o.Q) == 0 && math.Abs(second(f.Rel(rwy, o.Pos))) > 30 {
			s.lineupPath(o, rwy)
		} else if len(o.Q) == 0 {
			s.takeoff(o, rwy, p.Circuits)
		}
	case changed && (s.phase == model.PhPattern || s.phase == model.PhCleared) && prev == model.PhInbound && !p.Vector && p.VecStage == 0:
		// Already following its arrival path.
	case s.phase == model.PhInbound && p.Vector && p.VecHdg >= 0:
		o.FixedHdg, o.targetAlt, o.targetSpd = p.VecHdg, float64(p.VecAlt)-f.ElevFt, 250
	case changed && prev == model.PhInbound && p.VecHdg > 0:
		d, _ := f.Rel(rwy, o.Pos)
		o.Q = []Wp{{f.From(rwy, math.Max(d-3*geo.Nm, 5*geo.Nm), 0), 2000, 200, ""}, {f.From(rwy, 3*geo.Nm, 0), 1000, 160, ""}, {f.From(rwy, 0.05*geo.Nm, 0), 40, 135, "seuil"}}
		p.VecHdg = 0
	case changed && s.phase == model.PhInbound && !o.Gnd:
		d, c := f.Rel(s.R, o.Pos)
		o.Q = nil
		if pt := f.Point(via); pt != nil {
			o.Q = []Wp{{pt.Pos, 1500, 250, "hold"}}
		} else if p.Overhead {
			o.Q = []Wp{{f.From(s.R, 5*geo.Nm, 0), 1500, 300, ""}, {f.From(s.R, -f.Length/2, 0), 1500, 300, ""}, {f.From(s.R, -f.Length, 1.6*geo.Nm*k), 1500, 220, ""}}
			s.approach(o, s.R, true)
		} else if d > 2*geo.Nm && math.Abs(c) < 0.6*d {
			o.Q = []Wp{{f.From(s.R, math.Max(3.5*geo.Nm, math.Min(d*0.6, 6*geo.Nm)), 0), 1100, 180, ""}, {f.From(s.R, 0.05*geo.Nm, 0), 40, 135, "seuil"}}
		} else if d > 1*geo.Nm {
			o.Q = []Wp{{f.From(s.R, 3*geo.Nm, math.Copysign(1.5*geo.Nm, c)), 1300, 180, ""}, {f.From(s.R, 2.3*geo.Nm, 0), 750, 150, ""}, {f.From(s.R, 0.05*geo.Nm, 0), 40, 135, "seuil"}}
		} else {
			o.Q = []Wp{{f.From(s.R, -f.Length-0.5*geo.Nm, 1.6*geo.Nm*k), 1500, 220, ""}}
			s.approach(o, s.R, true)
		}
	case changed && s.phase == model.PhNew && o.Gnd && prev == model.PhRollout:
		to := f.Parking
		if p.Stand != nil {
			to = *p.Stand
		}
		if r := f.RouteTo(o.Pos, to); r != nil {
			for _, v := range r.Path {
				o.Q = append(o.Q, Wp{v, 0, 20, ""})
			}
		}
		o.Q = append(o.Q, Wp{to, 0, 20, ""})
	}
	// Cleared for take-off before the end of taxi: line up on getting there.
	if p != nil && s.phase == model.PhTakeoff && o.Gnd && !changed && len(o.Q) == 0 && math.Abs(second(f.Rel(rwy, o.Pos))) > 30 {
		s.lineupPath(o, rwy)
	}
	// Go-around ordered on final.
	if s.phase == model.PhPattern && prev == model.PhCleared && !o.Gnd {
		if d, c := f.Rel(s.R, o.Pos); d < 2*geo.Nm && math.Abs(c) < 0.4*geo.Nm {
			s.climbOut(o)
		}
	}
	if p != nil && p.IFR.App != "" && !p.IFR.Fix && !p.Vector && !o.Gnd && len(o.Q) > 0 { // 3 degree glide path
		d, _ := f.Rel(s.R, o.Pos)
		o.Q[0].Alt = math.Max(40, math.Min(o.Alt, d/geo.Nm*318+50))
	}
	tag := o.step(dt)
	switch tag {
	case "hold": // airborne holding
		c := o.Pos
		o.Q = []Wp{{c.Add(geo.Vec{X: -2 * geo.Nm, Y: 0}), o.Alt, 230, ""}, {c.Add(geo.Vec{X: -2 * geo.Nm, Y: 2 * geo.Nm}), o.Alt, 230, ""}, {c.Add(geo.Vec{X: 0, Y: 2 * geo.Nm}), o.Alt, 230, ""}, {c, o.Alt, 230, "hold"}}
	case "aligne":
		if s.phase == model.PhTakeoff {
			s.takeoff(o, rwy, p.Circuits)
		}
	case "rotation":
		o.Gnd = false
	case "seuil":
		if s.phase != model.PhCleared {
			s.climbOut(o)
			break
		}
		switch s.kind {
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
	case "touche":
		o.Gnd, o.Alt = true, 0
	}
	s.traffic(dt)
}

// traffic moves the other aircraft forward.
func (s *Sim) traffic(dt float64) {
	o := s.Own
	var keep []*simAC
	for _, n := range s.NPC {
		if n.homing && len(n.Q) > 0 {
			// Aims for the meeting point, then carries straight on.
			if v := o.Pos.Sub(n.Pos); v.Len() > 1.3*geo.Nm {
				lead := o.Pos.Add(geo.DirVec(o.Hdg).Mul(o.Spd * geo.Kt * v.Len() / (n.Spd * geo.Kt * 1.4)))
				n.Q[0] = Wp{n.Pos.Add(geo.DirVec(lead.Sub(n.Pos).Hdg()).Mul(12 * geo.Nm)), o.Alt, 260, ""}
			}
		}
		switch n.step(dt) {
		case "touche":
			n.Gnd, n.Alt = true, 0
		case "rotation":
			n.Gnd = false
		case "seuil":
		}
		if n.Loop && len(n.Q) == 0 {
			s.npcCircuit(n)
		}
		if len(n.Q) > 0 || n.Wait > 0 {
			keep = append(keep, n)
		}
	}
	s.NPC = keep
}

func second(_, b float64) float64 { return b }

func (s *Sim) climbOut(o *simAC) {
	o.Gnd = false
	o.Q = []Wp{{s.F.From(s.R, -s.F.Length, 0), 700, 170, ""}}
	s.pattern(o)
}

func (s *Sim) pattern(o *simAC) {
	f := s.F
	k := float64(f.PatternSide(s.R))
	o.Q = append(o.Q, Wp{f.From(s.R, -f.Length-0.7*geo.Nm, 0), 1000, 190, ""}, Wp{f.From(s.R, -f.Length-0.7*geo.Nm, 1.6*geo.Nm*k), 1500, 200, ""})
	s.approach(o, s.R, true)
}

func (s *Sim) takeoff(o *simAC, rwy string, circuits bool) {
	f := s.F
	d, _ := f.Rel(rwy, o.Pos)
	o.Hdg = f.RwyHdg(rwy)
	o.Q = []Wp{{f.From(rwy, math.Max(d-1100, -f.Length+100), 0), 0, 160, "rotation"}}
	if circuits {
		s.pattern(o)
		return
	}
	o.Q = append(o.Q, Wp{f.From(rwy, -f.Length-2*geo.Nm, 0), 1500, 260, ""}, Wp{f.From(rwy, -f.Length-13*geo.Nm, 0), 4000, 300, "hold"})
}

var npcID int

func (s *Sim) Npc(typ string, pos geo.Vec, alt, spd float64, q ...Wp) *simAC {
	npcID++
	n := &simAC{ID: "pnj" + string(rune('a'+npcID%26)) + phrase.HdgText(float64(npcID*5)), Typ: typ, Pos: pos, Alt: alt, Spd: spd, Q: q, FixedHdg: -1}
	if len(q) > 0 {
		n.Hdg = q[0].P.Sub(pos).Hdg()
	}
	s.NPC = append(s.NPC, n)
	return n
}

func (s *Sim) NpcLand(from float64) []Wp {
	f := s.F
	r := f.ArrCalm
	hp := f.HoldPos(f.Other(r))
	al, c := f.Rel(r, hp)
	return []Wp{{f.From(r, math.Min(2*geo.Nm, from-0.5*geo.Nm), 0), 650, 150, ""}, {f.From(r, 0, 0), 40, 135, "seuil"}, {f.From(r, -400, 0), 0, 125, "touche"}, {f.From(r, -1300, 0), 0, 35, ""},
		{f.From(r, al, 0), 0, 25, ""}, {hp, 0, 12, ""}, {f.From(r, al, math.Copysign(250, c)), 0, 15, ""}}
}

func (s *Sim) npcCircuit(n *simAC) {
	f, r := s.F, s.F.ArrCalm
	k := float64(f.PatternSide(r))
	s.approach(n, r, true)
	n.Q = append(n.Q, Wp{f.From(r, -500, 0), 0, 130, "touche"}, Wp{f.From(r, -1400, 0), 0, 145, "rotation"},
		Wp{f.From(r, -f.Length-0.7*geo.Nm, 0), 1000, 190, ""}, Wp{f.From(r, -f.Length-0.7*geo.Nm, 1.6*geo.Nm*k), 1500, 200, ""})
}

// Scenario adds traffic.
func (s *Sim) Scenario(k string) {
	f, r := s.F, s.F.ArrCalm
	switch k {
	case "none":
		s.NPC, s.Land = nil, nil
	case "final":
		s.Npc("F-16C_50", f.From(r, 5*geo.Nm, 0), 1600, 160, s.NpcLand(5*geo.Nm)...)
	case "runway":
		n := s.Npc("A-10C_2", f.From(r, -1500, 0), 0, 0, s.NpcLand(3 * geo.Nm)[4:]...)
		n.Gnd, n.Wait = true, 45
	case "conflict":
		o := s.Own
		if o.Gnd || o.Spd < 60 {
			return
		}
		ahead := o.Pos.Add(geo.DirVec(o.Hdg).Mul(o.Spd * geo.Kt * 50))
		side := o.Hdg + 90 + rand.Float64()*30
		start := ahead.Add(geo.DirVec(side).Mul(260 * geo.Kt * 50))
		n := s.Npc("Su-27", start, o.Alt, 260, Wp{start.Add(geo.DirVec(side + 180).Mul(15 * geo.Nm)), o.Alt, 260, ""})
		n.Hdg, n.homing = geo.Norm360(side+180), true
	case "targets":
		s.Land = nil
		at := s.Own.Pos.Add(geo.DirVec(s.Own.Hdg).Mul(15 * geo.Nm))
		for i, c := range []string{"T-72B", "T-72B", "BMP-2", "Ural-375"} {
			s.Land = append(s.Land, &simAC{ID: "cible" + phrase.Itoa(uint32(i)), Typ: c, Pos: at.Add(geo.DirVec(float64(i) * 70).Mul(90)), Side: "Enemies"})
		}
		s.Land = append(s.Land, &simAC{ID: "ami", Typ: "M-1 Abrams", Pos: at.Add(geo.DirVec(200).Mul(2500)), Side: "Allies"})
	case "bandits":
		for i, c := range []string{"MiG-29S", "MiG-29S", "Su-27"} {
			at := s.Own.Pos.Add(geo.DirVec(s.Own.Hdg + 15 + float64(i/2)*50).Mul(45 * geo.Nm)).Add(geo.DirVec(90).Mul(float64(i%2) * geo.Nm))
			n := s.Npc(c, at, 20000, 420, Wp{s.Own.Pos, 20000, 420, ""})
			n.Side = "Enemies"
		}
	case "busy":
		for i, c := range []string{"F-5E-3", "L-39ZA"} {
			n := s.Npc(c, f.From(r, float64(-i)*2*geo.Nm, 1.6*geo.Nm*float64(f.PatternSide(r))), 1500, 190)
			n.Hdg, n.Loop = geo.Norm360(f.RwyHdg(r)+180), true
			s.npcCircuit(n)
			if i == 1 {
				n.Q = n.Q[len(n.Q)-2:]
				n.Pos = f.From(r, -f.Length-0.2*geo.Nm, 0)
				n.Hdg, n.Alt = f.RwyHdg(r), 500
			}
		}
	}
}

// Feed passes the simulated positions to the engine.
func (s *Sim) Feed(e *atc.Engine, now time.Time) {
	x := s.Own.Obs(s.F)
	x.Side = "Allies"
	e.Tr.SetOwn(x, now)
	for _, n := range s.NPC {
		x := n.Obs(s.F)
		if x.Side = n.Side; x.Side == "" {
			x.Side = "Allies"
		}
		e.Tr.Put(x, now)
	}
	if s.CV = &e.CV; s.Ship != nil {
		x := s.Ship.Obs(s.F)
		x.Side, x.Hdg = "Allies", s.Ship.Hdg
		e.Tr.PutShip(x, now)
	}
	// Simulator: a cleared pass destroys some of the vehicles.
	if e.Cas == nil || !e.Cas.Hot {
		s.hitAt = now
	} else if now.Sub(s.hitAt) > 6*time.Second {
		var l []*simAC
		for _, x := range s.Land {
			if !slices.Contains(e.Cas.Ids, x.ID) || rand.Float64() < 0.3 {
				l = append(l, x)
			}
		}
		s.Land, s.hitAt = l, now.Add(time.Hour)
	}
	for _, x := range s.Land {
		o := x.Obs(s.F)
		o.Side, o.Land = x.Side, true
		e.Tr.PutShip(o, now)
	}
	e.Tr.SeesOthers = true
	e.WindDir, e.WindKt, e.WindOK, e.QNH = 290, 6, true, 1015
}

// Move puts the simulated aircraft into another airfield's frame.
func (s *Sim) Move(f *geo.Airfield) {
	old := s.F
	s.Own.Pos = f.Local(old.Geo(s.Own.Pos))
	s.Own.Alt += old.ElevFt - f.ElevFt
	s.Own.Q, s.NPC = nil, nil
	if !s.Own.Gnd {
		s.Own.Q = []Wp{{s.Own.Pos.Add(geo.DirVec(s.Own.Hdg).Mul(4 * geo.Nm)), 1500, 250, "hold"}}
	}
	s.F, s.R, s.phase, s.via = f, f.ArrCalm, "", ""
}

// boat makes the simulated aircraft follow the carrier's instructions.
func (s *Sim) boat(dt float64) {
	o, b := s.Own, s.CV
	s.Ship.Pos = s.Ship.Pos.Add(geo.DirVec(s.Ship.Hdg).Mul(s.Ship.Spd * geo.Kt * dt))
	brc, fb := s.Ship.Hdg, s.Ship.Hdg-9
	// at places a point behind and to the right of the ship.
	at := func(h, d, c float64) geo.Vec {
		return s.Ship.Pos.Add(geo.DirVec(h).Mul(-d * geo.Nm)).Add(geo.DirVec(h + 90).Mul(c * geo.Nm))
	}
	alt := func(ft float64) float64 { return ft - s.F.ElevFt } // above the sea
	circle := func(p geo.Vec, a, spd float64) {
		v := o.Pos.Sub(p)
		o.Q = []Wp{{p.Add(geo.DirVec(v.Hdg() - 40).Mul(1.8 * geo.Nm)), alt(a), spd, ""}}
	}
	if b == nil || b.Phase == "" {
		if len(o.Q) == 0 {
			o.Q = []Wp{{o.Pos.Add(geo.DirVec(o.Hdg - 60).Mul(2 * geo.Nm)), o.Alt, 280, ""}}
		}
		o.step(dt)
		return
	}
	type leg struct{ d, c, alt, spd, h float64 }
	var legs []leg
	switch b.Phase {
	case carrier.CvDeck, carrier.CvLaunch:
		o.Pos, o.Hdg, o.Spd, o.Alt, o.Q = s.Ship.Pos, brc, s.Ship.Spd, alt(66), nil
		return
	case carrier.CvHold:
		s.leg = 0
		circle(s.Ship.Pos, float64(b.Angels)*1000, 280)
	case carrier.CvMarshal:
		s.leg = 0
		circle(at(fb, float64(b.Angels+15), 0), float64(b.Angels)*1000, 250)
	case carrier.CvApproach:
		legs = []leg{{12, 0, 1200, 250, fb}, {6, 0, 1200, 160, fb}, {3.1, 0, 1200, 140, fb}, {0, 0, 66, 140, fb}}
	case carrier.CvBolter:
		legs = []leg{{-3, 0, 1200, 160, brc}, {-3, -3, 1200, 160, brc}, {6, -3, 1200, 160, brc}}
	default: // visual pattern
		legs = []leg{{4, 0.2, 800, 350, brc}, {-1, 0.2, 800, 330, brc}, {-1, -1.3, 700, 220, brc}, {0.6, -1.3, 600, 150, brc}, {1.4, -0.7, 450, 140, brc}, {0.8, 0, 330, 140, fb}, {0, 0, 66, 140, fb}}
	}
	if s.phase != b.Phase {
		if b.Phase != carrier.CvBall {
			s.leg = 0
		}
		s.phase = b.Phase
	}
	if legs != nil {
		s.leg = min(s.leg, len(legs)-1)
		l := legs[s.leg]
		p := at(l.h, l.d, l.c)
		if b.Phase == carrier.CvBall {
			l, p = leg{0, 0, 66, 140, fb}, s.Ship.Pos
		}
		a := l.alt
		if l.d == 0 { // glide path
			a = math.Tan(3.5*geo.Rad)*o.Pos.Sub(p).Len()/geo.Ft + 66
		}
		o.Q = []Wp{{p, alt(a), l.spd, ""}}
		if o.Pos.Sub(p).Len() < math.Max(0.12*geo.Nm, o.Spd*geo.Kt*6) && l.d != 0 {
			s.leg++
		}
		if l.d == 0 && o.Pos.Sub(p).Len() < 90 {
			if b.Phase == carrier.CvBall { // trap
				o.Pos, o.Hdg, o.Spd = s.Ship.Pos, brc, s.Ship.Spd
				return
			}
			s.leg = 0 // no ball call: go-around and another pattern
		}
	}
	o.step(dt)
}
