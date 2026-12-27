package main

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// Altitude et niveau de transition. DCS n'en a pas : Ogma prend les valeurs
// publiées quand il les connaît, et les calcule sinon.

// Terrains dont la valeur publiée diffère de celle de leur pays.
var fieldTA = map[string][2]int{"Tbilisi": {11000, 130}, "Soganlug": {11000, 130}, "Vaziani": {11000, 130}}

var taCache sync.Map // *Airfield : altitude calculée

// ta est l'altitude de transition d'un terrain, en pieds. Zéro : à l'époque
// de la guerre, tout se dit en altitude.
func (e *Engine) ta() int {
	z := zoneOf[e.F]
	if z == nil || z.Old {
		return 0
	}
	if x, ok := fieldTA[e.F.Name]; ok && e.F.Map == "Caucase" {
		return x[0]
	}
	if z.TA > 0 {
		return z.TA
	}
	if v, ok := taCache.Load(e.F); ok {
		return v.(int)
	}
	v := e.F.calcTA()
	taCache.Store(e.F, v)
	return v
}

// calcTA : 5000 pieds au moins, 3000 au-dessus du terrain (minimum OACI) et
// 2000 au-dessus du relief à 12 milles, arrondi au millier supérieur.
func (f *Airfield) calcTA() int {
	v := math.Max(5000, f.ElevFt+3000)
	if top, _, ok := f.around(f.Center(), 12*nm); ok {
		v = math.Max(v, top+2000)
	}
	return min(18000, int(math.Ceil(v/1000))*1000)
}

// qnhGap : pieds à ajouter à une altitude pour la lire au calage standard.
func (e *Engine) qnhGap() float64 {
	if e.QNH <= 0 {
		return 0
	}
	return (1013.25 - e.QNH) * 27.3
}

// tl est le niveau de transition, en centaines de pieds : le premier niveau
// multiple de 5 à 1000 pieds au moins au-dessus de l'altitude de transition.
func (e *Engine) tl() int {
	ta := e.ta()
	if ta == 0 {
		return 0
	}
	if ta == 18000 { // règle américaine
		switch in := e.QNH / 33.8639; {
		case e.QNH <= 0 || in >= 29.915:
			return 180
		case in >= 28.915:
			return 190
		}
		return 200
	}
	pub := zoneOf[e.F].TL
	if x, ok := fieldTA[e.F.Name]; ok {
		pub = x[1]
	}
	v := int(math.Ceil((float64(ta)+1000+e.qnhGap()-30)/500)) * 5
	return max(v, pub)
}

// tlText annonce le niveau de transition, sans rien aux États-Unis où il ne se
// dit pas à la radio.
func (e *Engine) tlText() string {
	if t := e.tl(); t > 0 && !e.us() {
		return fmt.Sprintf("transition level %03d", t)
	}
	return ""
}

// lvl dit une altitude à donner à un avion : en pieds jusqu'à l'altitude de
// transition, en niveau de vol au-dessus, jamais entre les deux.
func (e *Engine) lvl(v int) string {
	ta := e.ta()
	if ta == 0 || v <= ta {
		return fmt.Sprintf("%d feet", round(float64(v), 100))
	}
	return fmt.Sprintf("flight level %03d", max(round(float64(v), 500)/100, e.tl()))
}

// safeLvl fait de même pour une altitude qui protège du relief : par basse
// pression, le niveau de vol est relevé d'autant.
func (e *Engine) safeLvl(v int) string {
	if ta := e.ta(); ta > 0 && v > ta {
		return fmt.Sprintf("flight level %03d", max(up500(float64(v)+math.Max(0, e.qnhGap()))/100, e.tl()))
	}
	return e.lvl(v)
}

// down complète une descente qui traverse la couche de transition : pression du
// terrain et niveau de transition.
func (e *Engine) down(p *Pilot, o *Track, to int) string {
	ta := e.ta()
	if o == nil || ta == 0 || to > ta || o.AltFt <= float64(ta)+200 || !e.once(p, "tldown", 3*time.Minute) {
		return ""
	}
	return e.downText()
}

func (e *Engine) downText() string {
	s := ""
	if q := trim(e.qnhText()); q != "" {
		s = ", " + q
	}
	if t := e.tlText(); t != "" {
		s += ", " + t
	}
	return s
}

// inLayer dit si une altitude demandée tombe dans la couche de transition.
func (e *Engine) inLayer(v int) bool {
	ta := e.ta()
	return ta > 0 && v > ta && v < e.tl()*100
}

// saysTL répond à « say transition level ».
func (e *Engine) saysTL(p *Pilot) {
	ta := e.ta()
	if ta == 0 {
		e.say(p, "altimeter", "", "no transition level here, fly altitudes, %s", trim(e.qnhText()))
		return
	}
	e.say(p, "altimeter", "", "transition altitude %d feet, transition level %03d, %s", ta, e.tl(), trim(e.qnhText()))
}

// stdText donne le calage standard dans l'unité de l'avion.
func (e *Engine) stdText() (string, string) {
	typ := ""
	if e.Tr.Own != nil {
		typ = e.Tr.Own.Type
	}
	switch u := pressUnit(typ); {
	case e.HPa:
	case u == "inhg" || u == "" && e.us() || e.InHg:
		return "29.92", "29.92"
	case u == "mmhg":
		return "760 millimeters", "760 millimètres"
	}
	return "1013", "1013"
}

// transition suit le passage de la couche. Elle renvoie l'annonce de l'équipage
// quand l'avion la traverse, une fois par montée ou descente.
func (e *Engine) transition(p *Pilot) (en, fr string) {
	o, ta, tl := e.track(p), e.ta(), e.tl()
	if o == nil || ta == 0 || o.Ground {
		p.std = o != nil && !o.Ground && p.std
		return
	}
	if o.Pos.Sub(e.F.Center()).Len() > 150*nm {
		return
	}
	low := float64(tl)*100 - e.qnhGap() // altitude vraie du niveau de transition
	switch {
	case !p.std && o.AltFt > float64(ta):
		p.std = true
		if o.VS > 200 {
			a, b := e.stdText()
			return "Transition altitude, set " + a + ".", "Altitude de transition, calage " + b + "."
		}
	case p.std && o.AltFt < low-100 && o.VS < -200 || p.std && o.AltFt < float64(ta)-1000:
		p.std = false
		if q := trim(e.qnhText()); q != "" && o.VS < -200 {
			q, _, _ = strings.Cut(q, ", ")
			return "Transition level, set " + q + ".", "Niveau de transition, calage " + strings.TrimPrefix(strings.TrimPrefix(q, "QNH "), "altimeter ") + "."
		}
	}
	return
}

// interceptText donne le palier d'interception, avec la pression si la descente
// traverse la transition.
func (e *Engine) interceptText(p *Pilot, o *Track) string {
	v := e.intercept(p, o)
	return e.lvl(v) + e.down(p, o, v)
}

// transView : la ligne affichée dans la fenêtre.
func (e *Engine) transView() string {
	if ta := e.ta(); ta > 0 {
		return fmt.Sprintf("transition %d ft / FL %03d", ta, e.tl())
	}
	return ""
}
