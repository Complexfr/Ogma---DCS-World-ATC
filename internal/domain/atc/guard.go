package atc

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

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
		v := o.Pos.Sub(e.FieldPos(f))
		e.say(p, "", "", "you are %s %s of %s, field heading %s, contact %s Approach on %s", phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()), f.Name, e.Mag(geo.Norm360(v.Hdg()+180)), f.Name, station.Mhz(f.Freqs(station.Approach)[:1]))
	}
}

// toField returns the position of an airfield in the active airfield's coordinates.
func (e *Engine) FieldPos(f *geo.Airfield) geo.Vec {
	lat, lon := f.Geo(f.Center())
	return e.F.Local(lat, lon)
}

// divert picks the nearest airfield with a runway long enough for a fighter. not
// is the airfield to avoid.
func (e *Engine) divert(o *traffic.Track, not *geo.Airfield) (*geo.Airfield, float64) {
	var best *geo.Airfield
	bd := math.Inf(1)
	for _, long := range []bool{true, false} {
		for _, f := range geo.Fields {
			if f.Map != e.F.Map || f == not || long && f.Length < 1800 && !helo(o.Type) {
				continue
			}
			if d := e.FieldPos(f).Sub(o.Pos).Len(); d < bd {
				best, bd = f, d
			}
		}
		if best != nil {
			return best, bd
		}
	}
	return e.F, e.F.Center().Sub(o.Pos).Len()
}

func (e *Engine) divertText(f *geo.Airfield, o *traffic.Track) string {
	v := e.FieldPos(f).Sub(o.Pos)
	return fmt.Sprintf("nearest suitable airfield %s, heading %s, %s, runway %s %s, %d feet long, contact %s Approach on %s",
		f.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()), f.RwyA, f.RwyB, phrase.Round(f.Length/geo.Ft, 100), f.Name, station.Mhz(f.Freqs(station.Approach)[:1]))
}

// wantDivert: the pilot cannot or will not land here.
func (e *Engine) wantDivert(p *Pilot, q nlu.Parsed, o *traffic.Track) {
	if o == nil || o.Ground {
		e.say(p, "", "", "say your request")
		return
	}
	not := e.F.Main()
	if strings.Contains(q.Norm, "nearest") || strings.Contains(q.Norm, "closest") {
		not = nil
	}
	f, _ := e.divert(o, not)
	if f == e.F.Main() {
		p.Phase = PhLeft
		e.inbound(p, nlu.Parsed{Intent: "inbound", Request: true, Norm: "inbound"})
		return
	}
	p.stopIFR(true)
	p.Phase, p.Pending, p.Vector, p.Via = PhLeft, "", false, ""
	if p.IFR.On {
		p.IFR.Dest = f
	}
	e.say(p, "contact", "", "diversion approved, %s", e.divertText(f, o))
}

// ---- Emergency codes and radio failure -------------------------------------

// emergencyCode reacts to 7700, 7600 and 7500, read from the transponder.
func (e *Engine) emergencyCode(p *Pilot, o *traffic.Track, quiet bool) {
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
		if p.Phase == PhCleared {
			return // emergency already handled
		}
		arr, _ := e.Runways()
		e.say(p, "", "", "I observe your emergency squawk, runway %s is available, say nature of emergency and intentions", arr)
	case 7600:
		e.nordo(p, o)
	}
}

// nordo: radio failure. ATC transmits blind and clears the pilot without being asked.
func (e *Engine) nordo(p *Pilot, o *traffic.Track) {
	arr, _ := e.Runways()
	p.stopIFR(false)
	p.Rwy, p.Phase, p.Pending, p.Kind, p.Vector, p.Overhead = arr, PhCleared, "", "stop", false, false
	v := e.F.Center().Sub(o.Pos)
	e.say(p, "", "", "transmitting in the blind, radio failure observed, field heading %s, %s, runway %s, %s%scleared to land, if you read, ident", e.Mag(v.Hdg()), phrase.Miles(v.Len()), arr, e.WindText(), e.QnhText())
}

// ---- Failures reported by voice ----------------------------------------------

var faults = []struct{ key, name string }{
	{"gear", "landing gear problem"}, {"brake", "brake failure"}, {"hydraulic", "hydraulic failure"}, {"electric", "electrical failure"},
	{"radio", "radio problem"}, {"radar", "radar failure"}, {"navigation", "navigation failure"}, {"nose", "nose wheel problem"},
	{"flap", "flap problem"}, {"canopy", "canopy problem"}, {"flight control", "flight control problem"}, {"bird", "bird strike"},
}

func (e *Engine) fault(p *Pilot, q nlu.Parsed, o *traffic.Track) {
	name := "problem"
	for _, f := range faults {
		if strings.Contains(q.Norm, f.key) {
			name = f.name
			break
		}
	}
	if o != nil && o.Ground {
		p.Pending = ""
		if p.Phase == PhLineup || p.Phase == PhTakeoff {
			p.Phase = PhHold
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
	p.Kind, p.Overhead, p.Circuits, p.Phase = "stop", false, false, PhPattern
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
	if !e.GearSeen || e.Now().Sub(e.GearAt) > 5*time.Second {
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
		e.GearSeen = true // the value is reliable on this aircraft
	}
}

// gearWatch warns an aircraft on approach with its gear up.
func (e *Engine) gearWatch(p *Pilot, o *traffic.Track) {
	if e.gearText() != "gear appears up" || o.Ground || p.Phase != PhCleared || p.Kind != "stop" {
		return
	}
	l, d := o.Leg(e.F, p.Rwy)
	if l != "final" || d > 1.8*geo.Nm {
		return
	}
	if d < 0.6*geo.Nm {
		if o.Agl(e.F) < 500 && e.Once(p, "gearup", time.Minute) {
			e.goAround(p, "gear not down, ")
		}
		return
	}
	if e.Once(p, "gear", 45*time.Second) {
		e.say(p, "", "", "check gear, gear appears up")
	}
}
