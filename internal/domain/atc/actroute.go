package atc

import (
	"math"
	"regexp"
	"strconv"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

// ---- Route, heading and speed ---------------------------------------------------

var (
	reHeading = regexp.MustCompile(`\bheading (\d{1,3})\b`)
	reDegrees = regexp.MustCompile(`\b(\d{1,2}) degrees\b`)
	reKnots   = regexp.MustCompile(`\b(\d{3}) ?(?:knots|kt)?\b`)
)

func number(s string) int { n, _ := strconv.Atoi(s); return n }

// ownHeading approves the heading a pilot asks for: the terrain is theirs to avoid, and ATC says it.
func (e *Engine) ownHeading(r *request) {
	if e.grounded(r) {
		return
	}
	m := reHeading.FindStringSubmatch(r.q.Norm)
	if m == nil || number(m[1]) > 360 {
		e.Say(r.p, "", "", "say requested heading")
		return
	}
	h := number(m[1])
	if h == 0 {
		h = 360
	}
	r.p.Vector = false
	e.Say(r.p, "", "", "heading %03d approved, own terrain separation%s", h, e.TrafficTail(r.p))
}

// deviate lets a pilot go around the weather.
func (e *Engine) deviate(r *request) {
	if e.grounded(r) {
		return
	}
	r.p.Vector = false
	side := reSide.FindString(r.q.Norm)
	m := reDegrees.FindStringSubmatch(r.q.Norm)
	switch {
	case side != "" && m != nil:
		e.Say(r.p, "", "", "deviation approved, %d degrees %s, own terrain separation, report back on course%s", number(m[1]), side, e.TrafficTail(r.p))
	case side != "":
		e.Say(r.p, "", "", "deviation %s approved, own terrain separation, report back on course%s", side, e.TrafficTail(r.p))
	default:
		e.Say(r.p, "", "", "deviation approved, own terrain separation, report back on course%s", e.TrafficTail(r.p))
	}
}

// directTo clears a direct route to an airfield or a reporting point.
func (e *Engine) directTo(r *request) {
	p, o := r.p, r.o
	if e.grounded(r) {
		return
	}
	f := model.DestOf(r.q.Norm, e.F)
	if f == nil || o == nil {
		e.tellHeading(r) // the active airfield, or one of its points
		return
	}
	p.Vector = false
	if p.IFR.On {
		p.IFR.Dest = f
	}
	v := e.F.Local(f.Geo(f.Center())).Sub(o.Pos)
	e.Say(p, "", "", "route direct %s, heading %s, %s%s", f.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()), e.TrafficTail(p))
}

// ownSpeed approves a speed: no limit is published in DCS.
func (e *Engine) ownSpeed(r *request) {
	if e.grounded(r) {
		return
	}
	if m := reKnots.FindStringSubmatch(r.q.Norm); m != nil {
		e.Say(r.p, "", "", "speed %d knots approved", number(m[1]))
		return
	}
	e.Say(r.p, "", "", "no speed restriction, speed at your discretion")
}

// arrivalTime estimates the arrival from the present speed.
func (e *Engine) arrivalTime(r *request) {
	if e.grounded(r) {
		return
	}
	o := r.o
	if o == nil || o.GS < 1 {
		e.Say(r.p, "", "", "I do not have your position")
		return
	}
	f := model.DestOf(r.q.Norm, e.F)
	name, at := e.F.Name, e.F.Center()
	if f != nil {
		name, at = f.Name, e.F.Local(f.Geo(f.Center()))
	}
	d := at.Sub(o.Pos).Len()
	min := max(int(math.Round(d/geo.Nm/o.GS*60)), 1)
	e.Say(r.p, "", "", "%s, estimated %s in %d minutes", phrase.Miles(d), name, min)
}

// endRadar ends the radar service at the pilot's request.
func (e *Engine) endRadar(r *request) {
	p := r.p
	if e.grounded(r) {
		return
	}
	p.Vector, p.Pending = false, ""
	p.StopIFR(true)
	e.Say(p, "", "", "radar service terminated, resume own navigation")
}

// lowRoute is a flight at low level: military tactical, each pilot avoids the others.
func (e *Engine) lowRoute(r *request) {
	if e.grounded(r) {
		return
	}
	r.q.Intent, r.q.Norm = "regime", r.q.Norm+" cam tango"
	r.p.Pre += "low level route approved, "
	e.Regimes.Regime(r.p, r.q)
}

// tellPosition gives the radar position from the airfield.
func (e *Engine) tellPosition(r *request) {
	o := r.o
	if e.grounded(r) {
		return
	}
	if o == nil {
		e.Say(r.p, "", "", "I do not have your position, proceed visually")
		return
	}
	v := o.Pos.Sub(e.F.Center())
	e.Say(r.p, "", "", "your position is %s %s of %s, %d feet", phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()), e.F.Name, phrase.Round(o.AltFt, 100))
}
