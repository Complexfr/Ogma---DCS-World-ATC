package atc

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Transition altitude and level. DCS has none: Ogma uses the published values when
// it knows them, and computes them otherwise.

// Airfields whose published value differs from that of their country.
var fieldTA = map[string][2]int{"Tbilisi": {11000, 130}, "Soganlug": {11000, 130}, "Vaziani": {11000, 130}}

var taCache sync.Map // *Airfield: computed altitude

// Ta is the transition altitude of an airfield, in feet. Zero: in the wartime era,
// everything is given as an altitude.
func (e *Engine) Ta() int {
	z := geo.ZoneOf[e.F]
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
	v := e.F.CalcTA()
	taCache.Store(e.F, v)
	return v
}

// qnhGap: feet to add to an altitude to read it on the standard setting.
func (e *Engine) qnhGap() float64 {
	if e.QNH <= 0 {
		return 0
	}
	return (1013.25 - e.QNH) * 27.3
}

// Tl is the transition level, in hundreds of feet: the first level that is a
// multiple of 5 and at least 1000 feet above the transition altitude.
func (e *Engine) Tl() int {
	ta := e.Ta()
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
	pub := geo.ZoneOf[e.F].TL
	if x, ok := fieldTA[e.F.Name]; ok {
		pub = x[1]
	}
	v := int(math.Ceil((float64(ta)+1000+e.qnhGap()-30)/500)) * 5
	return max(v, pub)
}

// tlText announces the transition level, with nothing in the United States where
// it is not given on the radio.
func (e *Engine) tlText() string {
	if t := e.Tl(); t > 0 && !e.Us() {
		return fmt.Sprintf("transition level %03d", t)
	}
	return ""
}

// Lvl says an altitude to give to an aircraft: in feet up to the transition
// altitude, as a flight level above it, never in between.
func (e *Engine) Lvl(v int) string {
	ta := e.Ta()
	if ta == 0 || v <= ta {
		return fmt.Sprintf("%d feet", phrase.Round(float64(v), 100))
	}
	return fmt.Sprintf("flight level %03d", max(phrase.Round(float64(v), 500)/100, e.Tl()))
}

// SafeLvl does the same for an altitude that protects from terrain: in low
// pressure, the flight level is raised accordingly.
func (e *Engine) SafeLvl(v int) string {
	if ta := e.Ta(); ta > 0 && v > ta {
		return fmt.Sprintf("flight level %03d", max(geo.Up500(float64(v)+math.Max(0, e.qnhGap()))/100, e.Tl()))
	}
	return e.Lvl(v)
}

// down completes a descent that crosses the transition layer: airfield pressure
// and transition level.
func (e *Engine) down(p *Pilot, o *traffic.Track, to int) string {
	ta := e.Ta()
	if o == nil || ta == 0 || to > ta || o.AltFt <= float64(ta)+200 || !e.Once(p, "tldown", 3*time.Minute) {
		return ""
	}
	return e.downText()
}

func (e *Engine) downText() string {
	s := ""
	if q := Trim(e.QnhText()); q != "" {
		s = ", " + q
	}
	if t := e.tlText(); t != "" {
		s += ", " + t
	}
	return s
}

// inLayer tells whether a requested altitude falls in the transition layer.
func (e *Engine) inLayer(v int) bool {
	ta := e.Ta()
	return ta > 0 && v > ta && v < e.Tl()*100
}

// saysTL answers "say transition level".
func (e *Engine) saysTL(p *Pilot) {
	ta := e.Ta()
	if ta == 0 {
		e.say(p, "altimeter", "", "no transition level here, fly altitudes, %s", Trim(e.QnhText()))
		return
	}
	e.say(p, "altimeter", "", "transition altitude %d feet, transition level %03d, %s", ta, e.Tl(), Trim(e.QnhText()))
}

// stdText gives the standard setting in the aircraft's unit.
func (e *Engine) stdText() (string, string) {
	typ := ""
	if e.Tr.Own != nil {
		typ = e.Tr.Own.Type
	}
	switch u := pressUnit(typ); {
	case e.HPa:
	case u == "inhg" || u == "" && e.Us() || e.InHg:
		return "29.92", "29.92"
	case u == "mmhg":
		return "760 millimeters", "760 millimètres"
	}
	return "1013", "1013"
}

// Transition tracks the passage through the layer. It returns the crew's callout
// when the aircraft crosses it, once per climb or descent.
func (e *Engine) Transition(p *Pilot) (en, fr string) {
	o, ta, tl := e.track(p), e.Ta(), e.Tl()
	if o == nil || ta == 0 || o.Ground {
		p.std = o != nil && !o.Ground && p.std
		return
	}
	if o.Pos.Sub(e.F.Center()).Len() > 150*geo.Nm {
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
		if q := Trim(e.QnhText()); q != "" && o.VS < -200 {
			q, _, _ = strings.Cut(q, ", ")
			return "Transition level, set " + q + ".", "Niveau de transition, calage " + strings.TrimPrefix(strings.TrimPrefix(q, "QNH "), "altimeter ") + "."
		}
	}
	return
}

// interceptText gives the intercept level, with the pressure if the descent
// crosses the transition.
func (e *Engine) interceptText(p *Pilot, o *traffic.Track) string {
	v := e.intercept(p, o)
	return e.Lvl(v) + e.down(p, o, v)
}

// TransView: the line shown in the window.
func (e *Engine) TransView() string {
	if ta := e.Ta(); ta > 0 {
		return fmt.Sprintf("transition %d ft / FL %03d", ta, e.Tl())
	}
	return ""
}
