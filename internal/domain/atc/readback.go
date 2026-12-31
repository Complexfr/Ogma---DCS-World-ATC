package atc

import (
	"strings"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// reportable: what ATC asks to be reported.
var reportable = map[string]bool{"ready": true, "vacated": true, "airborne": true, "downwind": true, "base": true, "final": true, "initial": true, "position": true, "highkey": true, "lowkey": true, "leave": true, "sight": true, "dearmed": true}

// readback checks the readback. True if the message is fully handled.
func (e *Engine) readback(p *model.Pilot, q *nlu.Parsed) bool {
	fresh := e.Now().Sub(p.LastAt) < 40*time.Second && p.LastKind != ""
	if fresh && !q.Request && e.Ground.AlsoRunway(p.Last, q.Runway, p.LastRwy) {
		q.Runway = p.LastRwy // they read back the runway to hold short of
	}
	valid := q.Runway == e.F.RwyA || q.Runway == e.F.RwyB || fresh && q.Runway == p.LastRwy
	if q.Runway != "" && !valid {
		if fresh && p.LastRwy != "" {
			e.Say(p, p.LastKind, p.LastRwy, "negative, runway %s, I say again, %s", p.LastRwy, model.StripAgain(p.Last))
		} else {
			arr, dep := e.Runways()
			if o := e.Track(p); o != nil && o.Ground {
				arr = dep
			}
			if e.F.StripOf(q.Runway) != nil {
				e.Say(p, "", "", "negative, your runway is %s, request runway %s if required", p.Rwy, q.Runway)
				return true
			}
			e.Say(p, "", "", "there is no runway %s at %s, runway in use is %s", q.Runway, e.F.Name, arr)
		}
		return true
	}
	if !fresh {
		return false
	}
	if q.Runway != "" && p.LastRwy != "" && q.Runway != p.LastRwy && !q.Request {
		e.Say(p, p.LastKind, p.LastRwy, "negative, runway %s, I say again, %s", p.LastRwy, model.StripAgain(p.Last))
		return true
	}
	o := e.Track(p)
	leg := ""
	if o != nil && p.Rwy != "" {
		leg, _ = o.Leg(e.F, p.Rwy)
	}
	is := func(l ...string) bool {
		for _, x := range l {
			if q.Intent == x {
				return true
			}
		}
		return false
	}
	if q.Runway != "" && q.Runway == p.LastRwy && reOnlyRwy.MatchString(q.Norm) {
		return true // runway alone, correctly read back
	}
	echo := e.Now().Sub(p.LastAt) < 40*time.Second && !q.Request
	if q.Point != "" && q.Point == p.Via && o != nil && o.Pos.Sub(e.F.Point(p.Via).Pos).Len() < 3.5*geo.Nm && !desk.ReWill.MatchString(q.Norm) {
		return false // real report, even right after the instruction
	}
	if echo && is("altimeter", "wind") {
		return true // pressure or wind repeated with the instruction
	}
	if echo && q.Intent == "local" && q.Local != "" && (p.LastKind == "local" || p.LastKind == "join" || p.LastKind == "taxi") {
		return true // instructions repeated
	}
	switch p.LastKind {
	case "regime":
		if echo && (q.Intent == "regime" || q.Intent == "ifr" || q.Intent == "level" || q.Intent == "squawking" && strings.Contains(q.Norm, p.Code)) {
			return true
		}
	case "startup":
		if echo && is("startup", "altimeter", "wind") {
			return true
		}
	case "taxi":
		atHold := o != nil && o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() < 120
		if echo && is("taxi", "taxiback", "altimeter", "crossrwy") || echo && is("squawking") && strings.Contains(q.Norm, p.Code) || echo && is("ready", "position") && !strings.Contains(q.Norm, "ready") && !atHold {
			return true // correct: the controller stays silent
		}
	case "hold":
		if echo && is("ready", "ack") && !strings.Contains(q.Norm, "ready") {
			return true
		}
	case "lineup":
		if echo && is("lineup") {
			return true
		}
	case "takeoff":
		// "Taking off", "rolling", "cleared for takeoff": same meaning after the clearance.
		if is("takeoff", "ready", "lineup") && !q.Request {
			return true
		}
	case "join":
		if echo && (e.Now().Sub(p.LastAt) < 25*time.Second && is("inbound", "landing", "overhead", "position") || is("downwind", "base", "final", "initial") && o != nil && leg != q.Intent && q.Intent != "initial") {
			return true
		}
		if echo && is("downwind", "base", "final", "initial") && desk.ReWill.MatchString(q.Norm) {
			return true
		}
	case "land":
		if echo && is("landing", "final", "inbound") {
			return true
		}
	case "goaround":
		if q.Intent == "goaround" || echo && is("downwind", "position", "ack") && leg != "downwind" {
			return true
		}
	case "vector":
		if echo && is("vectors", "heading", "final") {
			return true
		}
	}
	return false
}

var reOnlyRwy = phrase.RegexpMust(`^runway \d+$`)
