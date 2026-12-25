package main

import (
	"math"
	"math/rand"
	"slices"
	"time"
)

// Simulateur : un avion qui obéit à l'ATC et du trafic scénarisé, pour
// s'entraîner et tester sans lancer DCS.

type wp struct {
	p        Vec
	alt, spd float64 // pieds au-dessus du terrain, noeuds
	tag      string
}

type simAC struct {
	id, typ   string
	pos       Vec
	hdg       float64
	spd, alt  float64
	q         []wp
	gnd       bool
	wait      float64
	loop      bool
	fixedHdg  float64
	targetAlt float64
	targetSpd float64
	homing    bool
	side      string
}

func (s *simAC) step(dt float64) (reached string) {
	if s.wait > 0 {
		s.wait -= dt
		s.spd = 0
		return ""
	}
	want, alt, spd := s.hdg, s.alt, 0.0
	if s.fixedHdg >= 0 && s.targetSpd > 0 {
		want, alt, spd = s.fixedHdg, s.targetAlt, s.targetSpd
	} else if len(s.q) > 0 {
		w := s.q[0]
		v := w.p.Sub(s.pos)
		want, alt, spd = v.Hdg(), w.alt, w.spd
		r := math.Max(12, s.spd*kt*dt*1.2)
		if !s.gnd {
			r = math.Max(r, s.spd*kt*7)
			if w.tag == "seuil" || w.tag == "touche" {
				r = math.Max(60, s.spd*kt*dt*1.2)
			}
		}
		if v.Len() < r {
			reached = w.tag
			s.q = s.q[1:]
		}
	}
	rate, acc := 6.0, 6.0
	if s.gnd {
		rate, acc = 60, 8
	}
	s.hdg = norm360(s.hdg + clamp(angDiff(want, s.hdg), -rate*dt, rate*dt))
	s.spd += clamp(spd-s.spd, -acc*dt, acc*dt)
	vs := 2200.0 / 60
	s.alt += clamp(alt-s.alt, -vs*dt, vs*dt)
	s.pos = s.pos.Add(dirVec(s.hdg).Mul(s.spd * kt * dt))
	return
}

func (s *simAC) obs(f *Airfield) Obs {
	lat, lon := f.Geo(s.pos)
	agl := s.alt * ft
	return Obs{ID: s.id, Type: s.typ, Lat: lat, Lon: lon, AltM: (f.ElevFt+s.alt)*ft + 2, AGLm: agl + 2}
}

type Sim struct {
	F     *Airfield
	R     string // piste suivie par ton avion
	Own   *simAC
	NPC   []*simAC
	phase string
	kind  string
	ga    bool
	via   string
	fix   bool
	Ship  *simAC // porte-avions, s'il est de la partie
	CV    *Boat
	leg   int
	Side  string
	Land  []*simAC // véhicules, pour le contrôleur avancé
	hitAt time.Time
}

func newSim(f *Airfield) *Sim { s := &Sim{F: f, R: f.ArrCalm}; s.Place("parking"); return s }

// Place remet l'avion simulé à un point de départ.
func (s *Sim) Place(where string) {
	f := s.F
	o := &simAC{id: "sim", typ: "FA-18C_hornet", fixedHdg: -1}
	r := f.ArrCalm
	s.R, s.Ship, s.leg = r, nil, 0
	k := float64(f.PatternSide(r))
	switch where {
	case "boat":
		s.Ship = &simAC{id: "bateau", typ: "CVN_73", pos: f.Center().Add(dirVec(270).Mul(45 * nm)), hdg: 300, spd: 25, fixedHdg: -1}
		o.pos, o.alt, o.spd = s.Ship.pos.Add(dirVec(160).Mul(32*nm)), 8000, 300
		o.q = []wp{{o.pos.Add(dirVec(340).Mul(3 * nm)), 8000, 300, "hold"}}
	case "inbound":
		o.pos, o.alt, o.spd = f.From(r, 12*nm, -7*nm*k), 1500, 250
		o.q = []wp{{f.From(r, 5*nm, -4*nm*k), 1500, 250, "hold"}}
	case "far":
		o.pos, o.alt, o.spd = f.From(r, 13*nm, 9*nm*k), 4000, 280
		o.q = []wp{{f.From(r, 6*nm, 7*nm*k), 4000, 250, "hold"}}
	case "downwind":
		o.pos, o.alt, o.spd = f.From(r, -f.Length-0.5*nm, 1.6*nm*k), 1500, 200
		o.q = []wp{{f.From(r, 0, 1.6*nm*k), 1500, 200, ""}}
		s.approach(o, r, false)
	case "hold":
		o.pos, o.gnd = f.HoldPos(f.DepCalm), true
	default:
		o.pos, o.gnd = f.Parking, true
	}
	if len(o.q) > 0 {
		o.hdg = o.q[0].p.Sub(o.pos).Hdg()
	} else {
		o.hdg = f.Course + 90
	}
	s.Own, s.phase, s.ga = o, "", false
}

func (s *Sim) approach(o *simAC, r string, full bool) {
	f := s.F
	side := 1.6 * nm * float64(f.PatternSide(r))
	if full {
		o.q = append(o.q, wp{f.From(r, 0, side), 1500, 200, ""})
	}
	o.q = append(o.q, wp{f.From(r, 2.6*nm, side), 1300, 180, ""}, wp{f.From(r, 2.6*nm, side/4), 900, 150, ""}, wp{f.From(r, 1.8*nm, 0), 600, 140, ""}, wp{f.From(r, 0.05*nm, 0), 40, 135, "seuil"})
}

func (s *Sim) taxiPath(o *simAC, rwy string, p *Pilot) {
	f := s.F
	if p != nil && p.hold != nil && p.holdRwy == rwy {
		o.q = nil
		for i, v := range p.hold.Path {
			w := wp{v, 0, 25, ""}
			if i == len(p.hold.Path)-1 {
				w.spd, w.tag = 15, "arret"
			}
			o.q = append(o.q, w)
		}
		return
	}
	hp := f.HoldPos(rwy)
	along, c := f.Rel(f.RwyA, hp)
	o.q = []wp{{f.From(f.RwyA, along, math.Copysign(220, c)), 0, 25, ""}, {hp, 0, 15, "arret"}}
}

// lineupPath va au seuil de décollage, en remontant la piste si besoin.
func (s *Sim) lineupPath(o *simAC, rwy string) {
	f := s.F
	d, _ := f.Rel(rwy, o.pos)
	start := f.From(rwy, -60, 0)
	if -d < 600 {
		start = f.From(rwy, math.Min(d, -60), 0)
	}
	o.q = []wp{{f.From(rwy, d, 0), 0, 12, ""}, {start, 0, 35, "aligne"}}
}

func (s *Sim) Step(dt float64, p *Pilot) {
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
		via = p.via
	}
	changed = changed || via != s.via
	s.via = via
	o.fixedHdg = -1
	fixed := p != nil && p.IFR.Fix && !s.fix
	s.fix = p != nil && p.IFR.Fix
	switch {
	case p == nil:
	case fixed: // axe final, puis plan de descente à 3 degrés
		d, _ := f.Rel(rwy, o.pos)
		o.q = []wp{{f.From(rwy, clamp(d-2.5*nm, 6.5*nm, 10*nm), 0), float64(p.vecAlt) - f.ElevFt, 200, ""}}
		for _, m := range []float64{5, 3, 1} {
			o.q = append(o.q, wp{f.From(rwy, m*nm, 0), 2000, 150, ""})
		}
		o.q = append(o.q, wp{f.From(rwy, 0.05*nm, 0), 40, 135, "seuil"})
		p.vecHdg = 0
	case p.IFR.Est:
	case changed && s.phase == phTaxi:
		s.taxiPath(o, rwy, p)
	case changed && s.phase == phLineup && o.gnd:
		if prev != phTakeoff && math.Abs(second(f.Rel(rwy, o.pos))) > 30 {
			s.lineupPath(o, rwy)
		}
	case changed && s.phase == phTakeoff && o.gnd:
		if len(o.q) == 0 && math.Abs(second(f.Rel(rwy, o.pos))) > 30 {
			s.lineupPath(o, rwy)
		} else if len(o.q) == 0 {
			s.takeoff(o, rwy, p.Circuits)
		}
	case changed && (s.phase == phPattern || s.phase == phCleared) && prev == phInbound && !p.Vector && p.vecStage == 0:
		// Suit déjà sa trajectoire d'arrivée.
	case s.phase == phInbound && p.Vector && p.vecHdg >= 0:
		o.fixedHdg, o.targetAlt, o.targetSpd = p.vecHdg, float64(p.vecAlt)-f.ElevFt, 250
	case changed && prev == phInbound && p.vecHdg > 0:
		d, _ := f.Rel(rwy, o.pos)
		o.q = []wp{{f.From(rwy, math.Max(d-3*nm, 5*nm), 0), 2000, 200, ""}, {f.From(rwy, 3*nm, 0), 1000, 160, ""}, {f.From(rwy, 0.05*nm, 0), 40, 135, "seuil"}}
		p.vecHdg = 0
	case changed && s.phase == phInbound && !o.gnd:
		d, c := f.Rel(s.R, o.pos)
		o.q = nil
		if pt := f.Point(via); pt != nil {
			o.q = []wp{{pt.Pos, 1500, 250, "hold"}}
		} else if p.Overhead {
			o.q = []wp{{f.From(s.R, 5*nm, 0), 1500, 300, ""}, {f.From(s.R, -f.Length/2, 0), 1500, 300, ""}, {f.From(s.R, -f.Length, 1.6*nm*k), 1500, 220, ""}}
			s.approach(o, s.R, true)
		} else if d > 2*nm && math.Abs(c) < 0.6*d {
			o.q = []wp{{f.From(s.R, math.Max(3.5*nm, math.Min(d*0.6, 6*nm)), 0), 1100, 180, ""}, {f.From(s.R, 0.05*nm, 0), 40, 135, "seuil"}}
		} else if d > 1*nm {
			o.q = []wp{{f.From(s.R, 3*nm, math.Copysign(1.5*nm, c)), 1300, 180, ""}, {f.From(s.R, 2.3*nm, 0), 750, 150, ""}, {f.From(s.R, 0.05*nm, 0), 40, 135, "seuil"}}
		} else {
			o.q = []wp{{f.From(s.R, -f.Length-0.5*nm, 1.6*nm*k), 1500, 220, ""}}
			s.approach(o, s.R, true)
		}
	case changed && s.phase == phNew && o.gnd && prev == phRollout:
		to := f.Parking
		if p.stand != nil {
			to = *p.stand
		}
		if r := f.RouteTo(o.pos, to); r != nil {
			for _, v := range r.Path {
				o.q = append(o.q, wp{v, 0, 20, ""})
			}
		}
		o.q = append(o.q, wp{to, 0, 20, ""})
	}
	// Autorisé à décoller avant la fin du roulage : aligne-toi en y arrivant.
	if p != nil && s.phase == phTakeoff && o.gnd && !changed && len(o.q) == 0 && math.Abs(second(f.Rel(rwy, o.pos))) > 30 {
		s.lineupPath(o, rwy)
	}
	// Remise de gaz ordonnée en finale.
	if s.phase == phPattern && prev == phCleared && !o.gnd {
		if d, c := f.Rel(s.R, o.pos); d < 2*nm && math.Abs(c) < 0.4*nm {
			s.climbOut(o)
		}
	}
	if p != nil && p.IFR.App != "" && !p.IFR.Fix && !p.Vector && !o.gnd && len(o.q) > 0 { // plan à 3 degrés
		d, _ := f.Rel(s.R, o.pos)
		o.q[0].alt = math.Max(40, math.Min(o.alt, d/nm*318+50))
	}
	tag := o.step(dt)
	switch tag {
	case "hold": // attente en vol
		c := o.pos
		o.q = []wp{{c.Add(Vec{-2 * nm, 0}), o.alt, 230, ""}, {c.Add(Vec{-2 * nm, 2 * nm}), o.alt, 230, ""}, {c.Add(Vec{0, 2 * nm}), o.alt, 230, ""}, {c, o.alt, 230, "hold"}}
	case "aligne":
		if s.phase == phTakeoff {
			s.takeoff(o, rwy, p.Circuits)
		}
	case "rotation":
		o.gnd = false
	case "seuil":
		if s.phase != phCleared {
			s.climbOut(o)
			break
		}
		switch s.kind {
		case "stop":
			hp := f.HoldPos(f.Other(s.R))
			al, c := f.Rel(s.R, hp)
			o.q = []wp{{f.From(s.R, -math.Min(500, f.Length*0.3), 0), 0, 120, "touche"}, {f.From(s.R, -math.Min(1300, f.Length-80), 0), 0, 30, ""}, {f.From(s.R, al, 0), 0, 25, ""}, {hp, 0, 12, ""}, {f.From(s.R, al, math.Copysign(220, c)), 0, 15, "libre"}}
		case "tg":
			o.q = []wp{{f.From(s.R, -500, 0), 0, 130, "touche"}, {f.From(s.R, -1500, 0), 0, 145, "rotation"}}
			s.pattern(o)
		default:
			s.climbOut(o)
		}
	case "touche":
		o.gnd, o.alt = true, 0
	}
	s.traffic(dt)
}

// traffic fait avancer les autres avions.
func (s *Sim) traffic(dt float64) {
	o := s.Own
	var keep []*simAC
	for _, n := range s.NPC {
		if n.homing && len(n.q) > 0 {
			// Vise le point de rencontre, puis continue tout droit.
			if v := o.pos.Sub(n.pos); v.Len() > 1.3*nm {
				lead := o.pos.Add(dirVec(o.hdg).Mul(o.spd * kt * v.Len() / (n.spd * kt * 1.4)))
				n.q[0] = wp{n.pos.Add(dirVec(lead.Sub(n.pos).Hdg()).Mul(12 * nm)), o.alt, 260, ""}
			}
		}
		switch n.step(dt) {
		case "touche":
			n.gnd, n.alt = true, 0
		case "rotation":
			n.gnd = false
		case "seuil":
		}
		if n.loop && len(n.q) == 0 {
			s.npcCircuit(n)
		}
		if len(n.q) > 0 || n.wait > 0 {
			keep = append(keep, n)
		}
	}
	s.NPC = keep
}

func second(_, b float64) float64 { return b }

func (s *Sim) climbOut(o *simAC) {
	o.gnd = false
	o.q = []wp{{s.F.From(s.R, -s.F.Length, 0), 700, 170, ""}}
	s.pattern(o)
}

func (s *Sim) pattern(o *simAC) {
	f := s.F
	k := float64(f.PatternSide(s.R))
	o.q = append(o.q, wp{f.From(s.R, -f.Length-0.7*nm, 0), 1000, 190, ""}, wp{f.From(s.R, -f.Length-0.7*nm, 1.6*nm*k), 1500, 200, ""})
	s.approach(o, s.R, true)
}

func (s *Sim) takeoff(o *simAC, rwy string, circuits bool) {
	f := s.F
	d, _ := f.Rel(rwy, o.pos)
	o.hdg = f.RwyHdg(rwy)
	o.q = []wp{{f.From(rwy, math.Max(d-1100, -f.Length+100), 0), 0, 160, "rotation"}}
	if circuits {
		s.pattern(o)
		return
	}
	o.q = append(o.q, wp{f.From(rwy, -f.Length-2*nm, 0), 1500, 260, ""}, wp{f.From(rwy, -f.Length-13*nm, 0), 4000, 300, "hold"})
}

var npcID int

func (s *Sim) npc(typ string, pos Vec, alt, spd float64, q ...wp) *simAC {
	npcID++
	n := &simAC{id: "pnj" + string(rune('a'+npcID%26)) + hdgText(float64(npcID*5)), typ: typ, pos: pos, alt: alt, spd: spd, q: q, fixedHdg: -1}
	if len(q) > 0 {
		n.hdg = q[0].p.Sub(pos).Hdg()
	}
	s.NPC = append(s.NPC, n)
	return n
}

func (s *Sim) npcLand(from float64) []wp {
	f := s.F
	r := f.ArrCalm
	hp := f.HoldPos(f.Other(r))
	al, c := f.Rel(r, hp)
	return []wp{{f.From(r, math.Min(2*nm, from-0.5*nm), 0), 650, 150, ""}, {f.From(r, 0, 0), 40, 135, "seuil"}, {f.From(r, -400, 0), 0, 125, "touche"}, {f.From(r, -1300, 0), 0, 35, ""},
		{f.From(r, al, 0), 0, 25, ""}, {hp, 0, 12, ""}, {f.From(r, al, math.Copysign(250, c)), 0, 15, ""}}
}

func (s *Sim) npcCircuit(n *simAC) {
	f, r := s.F, s.F.ArrCalm
	k := float64(f.PatternSide(r))
	s.approach(n, r, true)
	n.q = append(n.q, wp{f.From(r, -500, 0), 0, 130, "touche"}, wp{f.From(r, -1400, 0), 0, 145, "rotation"},
		wp{f.From(r, -f.Length-0.7*nm, 0), 1000, 190, ""}, wp{f.From(r, -f.Length-0.7*nm, 1.6*nm*k), 1500, 200, ""})
}

// Scenario ajoute du trafic.
func (s *Sim) Scenario(k string) {
	f, r := s.F, s.F.ArrCalm
	switch k {
	case "none":
		s.NPC, s.Land = nil, nil
	case "final":
		s.npc("F-16C_50", f.From(r, 5*nm, 0), 1600, 160, s.npcLand(5*nm)...)
	case "runway":
		n := s.npc("A-10C_2", f.From(r, -1500, 0), 0, 0, s.npcLand(3 * nm)[4:]...)
		n.gnd, n.wait = true, 45
	case "conflict":
		o := s.Own
		if o.gnd || o.spd < 60 {
			return
		}
		ahead := o.pos.Add(dirVec(o.hdg).Mul(o.spd * kt * 50))
		side := o.hdg + 90 + rand.Float64()*30
		start := ahead.Add(dirVec(side).Mul(260 * kt * 50))
		n := s.npc("Su-27", start, o.alt, 260, wp{start.Add(dirVec(side + 180).Mul(15 * nm)), o.alt, 260, ""})
		n.hdg, n.homing = norm360(side+180), true
	case "targets":
		s.Land = nil
		at := s.Own.pos.Add(dirVec(s.Own.hdg).Mul(15 * nm))
		for i, c := range []string{"T-72B", "T-72B", "BMP-2", "Ural-375"} {
			s.Land = append(s.Land, &simAC{id: "cible" + itoa(uint32(i)), typ: c, pos: at.Add(dirVec(float64(i) * 70).Mul(90)), side: "Enemies"})
		}
		s.Land = append(s.Land, &simAC{id: "ami", typ: "M-1 Abrams", pos: at.Add(dirVec(200).Mul(2500)), side: "Allies"})
	case "bandits":
		for i, c := range []string{"MiG-29S", "MiG-29S", "Su-27"} {
			at := s.Own.pos.Add(dirVec(s.Own.hdg + 15 + float64(i/2)*50).Mul(45 * nm)).Add(dirVec(90).Mul(float64(i%2) * nm))
			n := s.npc(c, at, 20000, 420, wp{s.Own.pos, 20000, 420, ""})
			n.side = "Enemies"
		}
	case "busy":
		for i, c := range []string{"F-5E-3", "L-39ZA"} {
			n := s.npc(c, f.From(r, float64(-i)*2*nm, 1.6*nm*float64(f.PatternSide(r))), 1500, 190)
			n.hdg, n.loop = norm360(f.RwyHdg(r)+180), true
			s.npcCircuit(n)
			if i == 1 {
				n.q = n.q[len(n.q)-2:]
				n.pos = f.From(r, -f.Length-0.2*nm, 0)
				n.hdg, n.alt = f.RwyHdg(r), 500
			}
		}
	}
}

// Feed transmet les positions simulées au moteur.
func (s *Sim) Feed(e *Engine, now time.Time) {
	x := s.Own.obs(s.F)
	x.Side = "Allies"
	e.Tr.SetOwn(x, now)
	for _, n := range s.NPC {
		x := n.obs(s.F)
		if x.Side = n.side; x.Side == "" {
			x.Side = "Allies"
		}
		e.Tr.Put(x, now)
	}
	if s.CV = &e.CV; s.Ship != nil {
		x := s.Ship.obs(s.F)
		x.Side, x.Hdg = "Allies", s.Ship.hdg
		e.Tr.PutShip(x, now)
	}
	// Simulateur : une passe autorisée détruit une partie des véhicules.
	if e.cas == nil || !e.cas.hot {
		s.hitAt = now
	} else if now.Sub(s.hitAt) > 6*time.Second {
		var l []*simAC
		for _, x := range s.Land {
			if !slices.Contains(e.cas.ids, x.id) || rand.Float64() < 0.3 {
				l = append(l, x)
			}
		}
		s.Land, s.hitAt = l, now.Add(time.Hour)
	}
	for _, x := range s.Land {
		o := x.obs(s.F)
		o.Side, o.Land = x.side, true
		e.Tr.PutShip(o, now)
	}
	e.Tr.SeesOthers = true
	e.WindDir, e.WindKt, e.WindOK, e.QNH = 290, 6, true, 1015
}

// Move replace l'avion simulé dans le repère d'un autre terrain.
func (s *Sim) Move(f *Airfield) {
	old := s.F
	s.Own.pos = f.Local(old.Geo(s.Own.pos))
	s.Own.alt += old.ElevFt - f.ElevFt
	s.Own.q, s.NPC = nil, nil
	if !s.Own.gnd {
		s.Own.q = []wp{{s.Own.pos.Add(dirVec(s.Own.hdg).Mul(4 * nm)), 1500, 250, "hold"}}
	}
	s.F, s.R, s.phase, s.via = f, f.ArrCalm, "", ""
}

// boat fait suivre à l'avion simulé les consignes du porte-avions.
func (s *Sim) boat(dt float64) {
	o, b := s.Own, s.CV
	s.Ship.pos = s.Ship.pos.Add(dirVec(s.Ship.hdg).Mul(s.Ship.spd * kt * dt))
	brc, fb := s.Ship.hdg, s.Ship.hdg-9
	// at place un point derrière et à droite du bateau.
	at := func(h, d, c float64) Vec {
		return s.Ship.pos.Add(dirVec(h).Mul(-d * nm)).Add(dirVec(h + 90).Mul(c * nm))
	}
	alt := func(ft float64) float64 { return ft - s.F.ElevFt } // au-dessus de la mer
	circle := func(p Vec, a, spd float64) {
		v := o.pos.Sub(p)
		o.q = []wp{{p.Add(dirVec(v.Hdg() - 40).Mul(1.8 * nm)), alt(a), spd, ""}}
	}
	if b == nil || b.Phase == "" {
		if len(o.q) == 0 {
			o.q = []wp{{o.pos.Add(dirVec(o.hdg - 60).Mul(2 * nm)), o.alt, 280, ""}}
		}
		o.step(dt)
		return
	}
	type leg struct{ d, c, alt, spd, h float64 }
	var legs []leg
	switch b.Phase {
	case cvDeck, cvLaunch:
		o.pos, o.hdg, o.spd, o.alt, o.q = s.Ship.pos, brc, s.Ship.spd, alt(66), nil
		return
	case cvHold:
		s.leg = 0
		circle(s.Ship.pos, float64(b.Angels)*1000, 280)
	case cvMarshal:
		s.leg = 0
		circle(at(fb, float64(b.Angels+15), 0), float64(b.Angels)*1000, 250)
	case cvApproach:
		legs = []leg{{12, 0, 1200, 250, fb}, {6, 0, 1200, 160, fb}, {3.1, 0, 1200, 140, fb}, {0, 0, 66, 140, fb}}
	case cvBolter:
		legs = []leg{{-3, 0, 1200, 160, brc}, {-3, -3, 1200, 160, brc}, {6, -3, 1200, 160, brc}}
	default: // circuit à vue
		legs = []leg{{4, 0.2, 800, 350, brc}, {-1, 0.2, 800, 330, brc}, {-1, -1.3, 700, 220, brc}, {0.6, -1.3, 600, 150, brc}, {1.4, -0.7, 450, 140, brc}, {0.8, 0, 330, 140, fb}, {0, 0, 66, 140, fb}}
	}
	if s.phase != b.Phase {
		if b.Phase != cvBall {
			s.leg = 0
		}
		s.phase = b.Phase
	}
	if legs != nil {
		s.leg = min(s.leg, len(legs)-1)
		l := legs[s.leg]
		p := at(l.h, l.d, l.c)
		if b.Phase == cvBall {
			l, p = leg{0, 0, 66, 140, fb}, s.Ship.pos
		}
		a := l.alt
		if l.d == 0 { // plan de descente
			a = math.Tan(3.5*rad)*o.pos.Sub(p).Len()/ft + 66
		}
		o.q = []wp{{p, alt(a), l.spd, ""}}
		if o.pos.Sub(p).Len() < math.Max(0.12*nm, o.spd*kt*6) && l.d != 0 {
			s.leg++
		}
		if l.d == 0 && o.pos.Sub(p).Len() < 90 {
			if b.Phase == cvBall { // appontage
				o.pos, o.hdg, o.spd = s.Ship.pos, brc, s.Ship.spd
				return
			}
			s.leg = 0 // sans annonce de la balle : remise de gaz et nouveau tour
		}
	}
	o.step(dt)
}
