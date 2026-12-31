package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Distress frequency: 121.5 and 243.0 MHz, monitored everywhere, even far from any
// airfield.
const svcGuard = "guard"

var guardFreqs = []float64{121.5, 243}

func init() {
	sideNames[svcGuard] = "Guard"
	for _, m := range sideFreqs {
		m[svcGuard] = guardFreqs
	}
}

var guardOrders = []order{
	od("mayday", `\bmayday\b|\bemergency\b|\b(engine|flame ?out|fire|ejecting|bailing)\b|\bpan pan\b`, "mayday mayday mayday;declaring an emergency"),
	od("divert", `\bdiver\w*\b|\b(nearest|closest) (field|airfield|airport|airbase|runway|base)\b|\bplace to land\b`, "request divert;nearest airfield"),
	od("lost", `\b(lost|position|where am i|vectors?|heading|steer|homing)\b`, "I am lost;request position;request heading"),
	od("radiocheck", `\bradio check\b|\bhow do you (read|hear)\b|\b(test|testing)\b`, "radio check"),
	od("sayagain", `\bsay again\b|\brepeat\b`, "say again"),
	od("ack", `\b(roger|copy|copied|wilco|thanks|thank you|disregard)\b`, "roger;wilco"),
}

func (e *Engine) guard(p *Pilot, in string) {
	o := e.Tr.Own
	if in == "radiocheck" {
		e.say(p, "", "", "you are on guard, use another frequency for radio checks")
		return
	}
	if o == nil {
		e.say(p, "", "", "I read you on guard, say your position")
		return
	}
	switch in {
	case "mayday":
		f, _ := e.divert(o, nil)
		e.say(p, "", "", "roger mayday, squawk 7700, %s, remain on this frequency if unable to change, rescue services alerted", e.divertText(f, o))
	case "divert":
		f, _ := e.divert(o, nil)
		e.say(p, "", "", "%s", e.divertText(f, o))
	case "lost":
		f, _ := e.divert(o, nil)
		v := o.Pos.Sub(e.fieldPos(f))
		e.say(p, "", "", "you are %s %s of %s, field heading %s, contact %s Approach on %s", miles(v.Len()), cardinal(v.Hdg()), f.Name, e.mag(norm360(v.Hdg()+180)), f.Name, mhz(f.Freqs(svcApproach)[:1]))
	}
}

// toField returns the position of an airfield in the active airfield's coordinates.
func (e *Engine) fieldPos(f *Airfield) Vec {
	lat, lon := f.Geo(f.Center())
	return e.F.Local(lat, lon)
}

// divert picks the nearest airfield with a runway long enough for a fighter. not
// is the airfield to avoid.
func (e *Engine) divert(o *Track, not *Airfield) (*Airfield, float64) {
	var best *Airfield
	bd := math.Inf(1)
	for _, long := range []bool{true, false} {
		for _, f := range fields {
			if f.Map != e.F.Map || f == not || long && f.Length < 1800 && !helo(o.Type) {
				continue
			}
			if d := e.fieldPos(f).Sub(o.Pos).Len(); d < bd {
				best, bd = f, d
			}
		}
		if best != nil {
			return best, bd
		}
	}
	return e.F, e.F.Center().Sub(o.Pos).Len()
}

func (e *Engine) divertText(f *Airfield, o *Track) string {
	v := e.fieldPos(f).Sub(o.Pos)
	return fmt.Sprintf("nearest suitable airfield %s, heading %s, %s, runway %s %s, %d feet long, contact %s Approach on %s",
		f.Name, e.mag(v.Hdg()), miles(v.Len()), f.RwyA, f.RwyB, round(f.Length/ft, 100), f.Name, mhz(f.Freqs(svcApproach)[:1]))
}

// wantDivert: the pilot cannot or will not land here.
func (e *Engine) wantDivert(p *Pilot, q Parsed, o *Track) {
	if o == nil || o.Ground {
		e.say(p, "", "", "say your request")
		return
	}
	not := e.F.main()
	if strings.Contains(q.Norm, "nearest") || strings.Contains(q.Norm, "closest") {
		not = nil
	}
	f, _ := e.divert(o, not)
	if f == e.F.main() {
		p.Phase = phLeft
		e.inbound(p, Parsed{Intent: "inbound", Request: true, Norm: "inbound"})
		return
	}
	p.stopIFR(true)
	p.Phase, p.Pending, p.Vector, p.via = phLeft, "", false, ""
	if p.IFR.On {
		p.IFR.Dest = f
	}
	e.say(p, "contact", "", "diversion approved, %s", e.divertText(f, o))
}

// ---- Emergency codes and radio failure -------------------------------------

// emergencyCode reacts to 7700, 7600 and 7500, read from the transponder.
func (e *Engine) emergencyCode(p *Pilot, o *Track, quiet bool) {
	if !e.XPOn() || !quiet || o.Ground {
		return
	}
	c := e.XPCode
	if c == p.emerg || c != 7700 && c != 7600 && c != 7500 {
		if c != 7700 && c != 7600 && c != 7500 {
			p.emerg = 0
		}
		return
	}
	p.emerg = c
	switch c {
	case 7500:
		e.say(p, "", "", "confirm squawking 7500")
	case 7700:
		if p.Phase == phCleared {
			return // emergency already handled
		}
		arr, _ := e.Runways()
		e.say(p, "", "", "I observe your emergency squawk, runway %s is available, say nature of emergency and intentions", arr)
	case 7600:
		e.nordo(p, o)
	}
}

// nordo: radio failure. ATC transmits blind and clears the pilot without being asked.
func (e *Engine) nordo(p *Pilot, o *Track) {
	arr, _ := e.Runways()
	p.stopIFR(false)
	p.Rwy, p.Phase, p.Pending, p.Kind, p.Vector, p.Overhead = arr, phCleared, "", "stop", false, false
	v := e.F.Center().Sub(o.Pos)
	e.say(p, "", "", "transmitting in the blind, radio failure observed, field heading %s, %s, runway %s, %s%scleared to land, if you read, ident", e.mag(v.Hdg()), miles(v.Len()), arr, e.windText(), e.qnhText())
}

// ---- Failures reported by voice ----------------------------------------------

var faults = []struct{ key, name string }{
	{"gear", "landing gear problem"}, {"brake", "brake failure"}, {"hydraulic", "hydraulic failure"}, {"electric", "electrical failure"},
	{"radio", "radio problem"}, {"radar", "radar failure"}, {"navigation", "navigation failure"}, {"nose", "nose wheel problem"},
	{"flap", "flap problem"}, {"canopy", "canopy problem"}, {"flight control", "flight control problem"}, {"bird", "bird strike"},
}

func (e *Engine) fault(p *Pilot, q Parsed, o *Track) {
	name := "problem"
	for _, f := range faults {
		if strings.Contains(q.Norm, f.key) {
			name = f.name
			break
		}
	}
	if o != nil && o.Ground {
		p.Pending = ""
		if p.Phase == phLineup || p.Phase == phTakeoff {
			p.Phase = phHold
		}
		e.say(p, "", "", "roger %s, hold position, say if you need assistance or taxi back", name)
		return
	}
	switch name {
	case "radar failure", "navigation failure":
		e.say(p, "", "", "roger %s, vectors available, say intentions", name)
		return
	case "radio problem":
		e.say(p, "", "", "read you five by five, if you lose contact squawk 7600")
		return
	}
	e.setArr(p, q)
	p.Kind, p.Overhead, p.Circuits, p.Phase = "stop", false, false, phPattern
	tail := "emergency services standing by"
	if name == "landing gear problem" {
		tail = "low approach available for a gear check, " + tail
		if s := e.gearText(); s != "" {
			tail = s + ", " + tail
		}
	}
	e.say(p, "join", p.Rwy, "roger %s, priority landing runway %s, %s, do you declare an emergency", name, p.Rwy, tail)
}

// gearText says what the tower sees of the landing gear, when DCS provides it.
func (e *Engine) gearText() string {
	if !e.gearSeen || e.Now().Sub(e.GearAt) > 5*time.Second {
		return ""
	}
	switch {
	case e.Gear > 0.95:
		return "gear appears down"
	case e.Gear < 0.05:
		return "gear appears up"
	}
	return "gear appears partially down"
}

// SetGear receives the gear position: 0 up, 1 down.
func (e *Engine) SetGear(v float64) {
	e.Gear, e.GearAt = v, e.Now()
	if o := e.Tr.Own; o != nil && o.Ground && v > 0.95 {
		e.gearSeen = true // the value is reliable on this aircraft
	}
}

// gearWatch warns an aircraft on approach with its gear up.
func (e *Engine) gearWatch(p *Pilot, o *Track) {
	if e.gearText() != "gear appears up" || o.Ground || p.Phase != phCleared || p.Kind != "stop" {
		return
	}
	l, d := o.Leg(e.F, p.Rwy)
	if l != "final" || d > 1.8*nm {
		return
	}
	if d < 0.6*nm {
		if o.agl(e.F) < 500 && e.once(p, "gearup", time.Minute) {
			e.goAround(p, "gear not down, ")
		}
		return
	}
	if e.once(p, "gear", 45*time.Second) {
		e.say(p, "", "", "check gear, gear appears up")
	}
}
