package atc

import (
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

func (e *Engine) guard(p *model.Pilot, in string) {
	o := e.Tr.Own
	if in == "radiocheck" {
		e.Say(p, "", "", "you are on guard, use another frequency for radio checks")
		return
	}
	if o == nil {
		e.Say(p, "", "", "I read you on guard, say your position")
		return
	}
	switch in {
	case "mayday":
		f, _ := e.Diverts.Divert(o, nil)
		e.Say(p, "", "", "roger mayday, squawk 7700, %s, remain on this frequency if unable to change, rescue services alerted", e.Diverts.DivertText(f, o))
	case "divert":
		f, _ := e.Diverts.Divert(o, nil)
		e.Say(p, "", "", "%s", e.Diverts.DivertText(f, o))
	case "lost":
		f, _ := e.Diverts.Divert(o, nil)
		v := o.Pos.Sub(e.FieldPos(f))
		e.Say(p, "", "", "you are %s %s of %s, field heading %s, contact %s Approach on %s", phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()), f.Name, e.Mag(geo.Norm360(v.Hdg()+180)), f.Name, station.Mhz(f.Freqs(station.Approach)[:1]))
	}
}

// ---- Emergency codes and radio failure -------------------------------------

// emergencyCode reacts to 7700, 7600 and 7500, read from the transponder.
func (e *Engine) emergencyCode(p *model.Pilot, o *traffic.Track, quiet bool) {
	if !e.Regimes.XPOn() || !quiet || o.Ground {
		return
	}
	c := e.Transponder.XPCode
	if c == p.Emerg || c != 7700 && c != 7600 && c != 7500 {
		if c != 7700 && c != 7600 && c != 7500 {
			p.Emerg = 0
		}
		return
	}
	p.Emerg = c
	switch c {
	case 7500:
		e.Say(p, "", "", "confirm squawking 7500")
	case 7700:
		if p.Phase == model.PhCleared {
			return // emergency already handled
		}
		arr, _ := e.Runways()
		e.Say(p, "", "", "I observe your emergency squawk, runway %s is available, say nature of emergency and intentions", arr)
	case 7600:
		e.nordo(p, o)
	}
}

// nordo: radio failure. ATC transmits blind and clears the pilot without being asked.
func (e *Engine) nordo(p *model.Pilot, o *traffic.Track) {
	arr, _ := e.Runways()
	p.StopIFR(false)
	p.Rwy, p.Phase, p.Pending, p.Kind, p.Vector, p.Overhead = arr, model.PhCleared, "", "stop", false, false
	v := e.F.Center().Sub(o.Pos)
	e.Say(p, "", "", "transmitting in the blind, radio failure observed, field heading %s, %s, runway %s, %s%scleared to land, if you read, ident", e.Mag(v.Hdg()), phrase.Miles(v.Len()), arr, e.WindText(), e.QnhText())
}

// ---- Failures reported by voice ----------------------------------------------

var faults = []struct{ key, name string }{
	{"gear", "landing gear problem"}, {"brake", "brake failure"}, {"hydraulic", "hydraulic failure"}, {"electric", "electrical failure"},
	{"radio", "radio problem"}, {"radar", "radar failure"}, {"navigation", "navigation failure"}, {"nose", "nose wheel problem"},
	{"flap", "flap problem"}, {"canopy", "canopy problem"}, {"flight control", "flight control problem"}, {"bird", "bird strike"},
}

func (e *Engine) fault(p *model.Pilot, q nlu.Parsed, o *traffic.Track) {
	name := "problem"
	for _, f := range faults {
		if strings.Contains(q.Norm, f.key) {
			name = f.name
			break
		}
	}
	if o != nil && o.Ground {
		p.Pending = ""
		if p.Phase == model.PhLineup || p.Phase == model.PhTakeoff {
			p.Phase = model.PhHold
		}
		e.Say(p, "", "", "roger %s, hold position, say if you need assistance or taxi back", name)
		return
	}
	switch name {
	case "radar failure", "navigation failure":
		e.Say(p, "", "", "roger %s, vectors available, say intentions", name)
		return
	case "radio problem":
		e.Say(p, "", "", "read you five by five, if you lose contact squawk 7600")
		return
	}
	e.SetArr(p, q)
	p.Kind, p.Overhead, p.Circuits, p.Phase = "stop", false, false, model.PhPattern
	tail := "emergency services standing by"
	if name == "landing gear problem" {
		tail = "low approach available for a gear check, " + tail
		if s := e.gearText(); s != "" {
			tail = s + ", " + tail
		}
	}
	e.Say(p, "join", p.Rwy, "roger %s, priority landing runway %s, %s, do you declare an emergency", name, p.Rwy, tail)
}

// gearText says what the tower sees of the landing gear, when DCS provides it.
func (e *Engine) gearText() string {
	if !e.GearSeen || e.Now().Sub(e.GearAt) > config.Guard.GearFresh {
		return ""
	}
	switch {
	case e.Gear > config.Guard.GearDown:
		return "gear appears down"
	case e.Gear < config.Guard.GearUp:
		return "gear appears up"
	}
	return "gear appears partially down"
}

// SetGear receives the gear position: 0 up, 1 down.
func (e *Engine) SetGear(v float64) {
	e.Gear, e.GearAt = v, e.Now()
	if o := e.Tr.Own; o != nil && o.Ground && v > config.Guard.GearDown {
		e.GearSeen = true // the value is reliable on this aircraft
	}
}

// gearWatch warns an aircraft on approach with its gear up.
func (e *Engine) gearWatch(p *model.Pilot, o *traffic.Track) {
	if e.gearText() != "gear appears up" || o.Ground || p.Phase != model.PhCleared || p.Kind != "stop" {
		return
	}
	l, d := o.Leg(e.F, p.Rwy)
	if l != "final" || d > config.Guard.GearFrom {
		return
	}
	if d < config.Guard.GearGoAround {
		if o.Agl(e.F) < config.Guard.GearGoAroundUnder && e.Once(p, "gearup", config.Guard.GearGoAroundEvery) {
			e.Runway.GoAround(p, "gear not down, ")
		}
		return
	}
	if e.Once(p, "gear", config.Guard.GearEvery) {
		e.Say(p, "", "", "check gear, gear appears up")
	}
}
