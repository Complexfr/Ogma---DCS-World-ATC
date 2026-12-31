package main

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// Transition altitude and level. DCS has none: Ogma uses the published values when
// it knows them, and computes them otherwise.

// Airfields whose published value differs from that of their country.
var fieldTA = map[string][2]int{"Tbilisi": {11000, 130}, "Soganlug": {11000, 130}, "Vaziani": {11000, 130}}

var taCache sync.Map // *Airfield: computed altitude

// ta is the transition altitude of an airfield, in feet. Zero: in the wartime era,
// everything is given as an altitude.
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

// calcTA: at least 5000 feet, 3000 above the airfield (ICAO minimum) and 2000
// above the terrain within 12 miles, rounded up to the next thousand.
func (f *Airfield) calcTA() int {
	v := math.Max(5000, f.ElevFt+3000)
	if top, _, ok := f.around(f.Center(), 12*nm); ok {
		v = math.Max(v, top+2000)
	}
	return min(18000, int(math.Ceil(v/1000))*1000)
}

// qnhGap: feet to add to an altitude to read it on the standard setting.
func (e *Engine) qnhGap() float64 {
	if e.QNH <= 0 {
		return 0
	}
	return (1013.25 - e.QNH) * 27.3
}

// tl is the transition level, in hundreds of feet: the first level that is a
// multiple of 5 and at least 1000 feet above the transition altitude.
func (e *Engine) tl() int {
	ta := e.ta()
	if ta == 0 {
		return 0
	}
	if ta == 18000 { // American rule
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

// tlText announces the transition level, with nothing in the United States where
// it is not given on the radio.
func (e *Engine) tlText() string {
	if t := e.tl(); t > 0 && !e.us() {
		return fmt.Sprintf("transition level %03d", t)
	}
	return ""
}

// lvl says an altitude to give to an aircraft: in feet up to the transition
// altitude, as a flight level above it, never in between.
func (e *Engine) lvl(v int) string {
	ta := e.ta()
	if ta == 0 || v <= ta {
		return fmt.Sprintf("%d feet", round(float64(v), 100))
	}
	return fmt.Sprintf("flight level %03d", max(round(float64(v), 500)/100, e.tl()))
}

// safeLvl does the same for an altitude that protects from terrain: in low
// pressure, the flight level is raised accordingly.
func (e *Engine) safeLvl(v int) string {
	if ta := e.ta(); ta > 0 && v > ta {
		return fmt.Sprintf("flight level %03d", max(up500(float64(v)+math.Max(0, e.qnhGap()))/100, e.tl()))
	}
	return e.lvl(v)
}

// down completes a descent that crosses the transition layer: airfield pressure
// and transition level.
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

// inLayer tells whether a requested altitude falls in the transition layer.
func (e *Engine) inLayer(v int) bool {
	ta := e.ta()
	return ta > 0 && v > ta && v < e.tl()*100
}

// saysTL answers "say transition level".
func (e *Engine) saysTL(p *Pilot) {
	ta := e.ta()
	if ta == 0 {
		e.say(p, "altimeter", "", "no transition level here, fly altitudes, %s", trim(e.qnhText()))
		return
	}
	e.say(p, "altimeter", "", "transition altitude %d feet, transition level %03d, %s", ta, e.tl(), trim(e.qnhText()))
}

// stdText gives the standard setting in the aircraft's unit.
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

// transition tracks the passage through the layer. It returns the crew's callout
// when the aircraft crosses it, once per climb or descent.
func (e *Engine) transition(p *Pilot) (en, fr string) {
	o, ta, tl := e.track(p), e.ta(), e.tl()
	if o == nil || ta == 0 || o.Ground {
		p.std = o != nil && !o.Ground && p.std
		return
	}
	if o.Pos.Sub(e.F.Center()).Len() > 150*nm {
		return
	}
	low := float64(tl)*100 - e.qnhGap() // true altitude of the transition level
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

// interceptText gives the intercept level, with the pressure if the descent
// crosses the transition.
func (e *Engine) interceptText(p *Pilot, o *Track) string {
	v := e.intercept(p, o)
	return e.lvl(v) + e.down(p, o, v)
}

// transView: the line shown in the window.
func (e *Engine) transView() string {
	if ta := e.ta(); ta > 0 {
		return fmt.Sprintf("transition %d ft / FL %03d", ta, e.tl())
	}
	return ""
}
