package main

import (
	"math"
	"math/rand/v2"
	"time"
)

// Portée radio : horizon radio (terre 4/3) et relief entre l'antenne et l'avion.
// Le relief est le point haut de mailles de 5 km : seule une gêne franche coupe.

const (
	sigWeak    = 0.7       // en dessous : souffle et coupures
	earthRad   = 8495000.0 // mètres, avec la réfraction
	nearRadio  = 10 * nm   // toujours entendu autour du terrain
	blockWeak  = 300.0     // pieds au-dessus de la ligne de vue
	blockTotal = 1200.0
)

// antenna donne la position et l'altitude (pieds) de l'antenne d'une position.
// Sans position connue, ok est faux.
func (e *Engine) antenna(svc string) (at Vec, ground, alt float64, ok bool) {
	elev := e.F.ElevFt
	switch svc {
	case svcAwacs, svcCivil, svcMilitary:
		return
	case svcMarshal, svcBoat, svcBoatApp:
		if c := e.carrier(); c != nil {
			return c.Pos, 0, 130, true
		}
		return
	case svcJtac:
		if e.cas != nil {
			g := e.groundFt(e.cas.pos)
			return e.cas.pos, g, g + 10, true
		}
		if c := e.target(); c != nil {
			return c.pos, c.alt, c.alt + 10, true
		}
		return
	case svcApproach:
		return e.F.Center(), elev, elev + 200, true
	case svcGuard:
		return
	}
	return e.F.Center(), elev, elev + 100, true
}

func (e *Engine) groundFt(p Vec) float64 {
	if r := reliefs[e.F.Map]; r != nil {
		lat, lon := e.F.Geo(p)
		if h, ok := r.at(lat, lon); ok {
			return h
		}
	}
	return 0
}

// signal dit comment une position te reçoit : 1 très bien, 0 pas du tout.
func (e *Engine) signal(svc string) float64 {
	o := e.Tr.Own
	if o == nil || svc == svcGuard {
		return 1
	}
	at, ground, alt, ok := e.antenna(svc)
	if !ok {
		if svc == svcAwacs || routeSvc(svc) {
			// Relais nombreux, ou antenne très haute : seul un vol sous les
			// crêtes voisines gêne la liaison.
			if top, _, in := e.F.around(o.Pos, 8*nm); in && !o.Ground && o.AltFt < top-1500 {
				return 0.4
			}
		}
		return 1
	}
	d := o.Pos.Sub(at).Len()
	if d < nearRadio {
		return 1
	}
	q := 1.0
	reach := 1.23 * (math.Sqrt(math.Max(alt-ground, 0)) + math.Sqrt(math.Max(o.AltFt-ground, 30))) * nm
	switch x := d / reach; {
	case x > 1.05:
		return 0
	case x > 0.8:
		q = 1 - (x-0.8)*2.4
	}
	const step = 3000.0
	dir := at.Sub(o.Pos).Mul(1 / d)
	worst := 0.0
	for s := 8000.0; s < d-8000; s += step {
		line := o.AltFt + (alt-o.AltFt)*s/d - s*(d-s)/(2*earthRad)/ft
		worst = math.Max(worst, e.groundFt(o.Pos.Add(dir.Mul(s)))-line)
	}
	switch {
	case worst > blockTotal:
		return 0
	case worst > blockWeak:
		q = math.Min(q, 0.65-0.3*(worst-blockWeak)/(blockTotal-blockWeak))
	}
	return q
}

// reached dit si la liaison existe ; toujours vraie sans la portée réaliste.
func (e *Engine) inReach(svc string) bool {
	if !e.Range || !e.onAir {
		return true
	}
	if svc == "" {
		svc = svcTower
	}
	return e.signal(svc) > 0
}

const tooFar = "hors de portée radio : monte ou rapproche-toi"

// weakNote prévient une fois de temps en temps que la liaison est mauvaise.
func (e *Engine) weakNote(p *Pilot, svc string) {
	if e.Range && e.signal(svc) < sigWeak && e.once(p, "weak", 5*time.Minute) {
		p.pre += "you are weak and broken, "
	}
}

func (e *Engine) readability(p *Pilot) string {
	if e.Range && e.onAir && e.signal(p.Svc) < sigWeak {
		return "read you three by five"
	}
	return "read you five by five"
}

// weaken ajoute le souffle et les coupures d'une liaison faible.
func weaken(x []float32, rate int, q, vol float64) []float32 {
	if q >= sigWeak || rate == 0 {
		return x
	}
	bad := clamp((sigWeak-q)/sigWeak, 0, 1)
	gain, cut := 1.0, 0
	for i := range x {
		if cut--; cut <= 0 {
			cut = rate/20 + rand.IntN(rate/8)
			if gain = 1 - 0.3*bad; rand.Float64() < 0.12*bad {
				gain = 0.15
			}
		}
		n := (rand.Float64()*2 - 1) * (0.02 + 0.09*bad) * vol
		x[i] = float32(clamp(float64(x[i])*gain+n, -1, 1))
	}
	return x
}
