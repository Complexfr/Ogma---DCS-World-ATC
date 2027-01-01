package atc

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// reportable: what ATC asks to be reported.
var reportable = map[string]bool{"ready": true, "vacated": true, "airborne": true, "downwind": true, "base": true, "final": true, "initial": true, "position": true, "highkey": true, "lowkey": true, "leave": true, "sight": true, "dearmed": true}

// readback checks the readback. True if the message is fully handled.
func (e *Engine) readback(p *model.Pilot, q *nlu.Parsed) bool {
	fresh := e.Now().Sub(p.LastAt) < config.Talk.Answer && p.LastKind != ""
	if fresh && !q.Request && e.Ground.AlsoRunway(p.Last, q.Runway, p.LastRwy) {
		q.Runway = p.LastRwy // they read back the runway to hold short of
	}
	if e.asksToCross(p, q, fresh) {
		return false
	}
	if q.Runway != "" && !e.ownRunway(p, q, fresh) {
		e.noSuchRunway(p, q, fresh)
		return true
	}
	if !fresh {
		return false
	}
	if q.Runway != "" && p.LastRwy != "" && q.Runway != p.LastRwy && !q.Request {
		e.Say(p, p.LastKind, p.LastRwy, "negative, runway %s, I say again, %s", p.LastRwy, model.StripAgain(p.Last))
		return true
	}
	return e.readsBack(p, q)
}

// asksToCross: the runway they name is on their way, and is not the one they use.
func (e *Engine) asksToCross(p *model.Pilot, q *nlu.Parsed, fresh bool) bool {
	return q.Intent == "crossrwy" && (q.Request || !fresh) && e.Ground.OnRoute(p, q.Runway)
}

// ownRunway: the runway in use, or the one ATC has just said.
func (e *Engine) ownRunway(p *model.Pilot, q *nlu.Parsed, fresh bool) bool {
	return q.Runway == e.F.RwyA || q.Runway == e.F.RwyB || fresh && q.Runway == p.LastRwy
}

// noSuchRunway corrects a runway that is not one of this airfield.
func (e *Engine) noSuchRunway(p *model.Pilot, q *nlu.Parsed, fresh bool) {
	if fresh && p.LastRwy != "" {
		e.Say(p, p.LastKind, p.LastRwy, "negative, runway %s, I say again, %s", p.LastRwy, model.StripAgain(p.Last))
		return
	}
	arr, dep := e.Runways()
	if o := e.Track(p); o != nil && o.Ground {
		arr = dep
	}
	if e.F.StripOf(q.Runway) != nil {
		e.Say(p, "", "", "negative, your runway is %s, request runway %s if required", p.Rwy, q.Runway)
		return
	}
	e.Say(p, "", "", "there is no runway %s at %s, runway in use is %s", q.Runway, e.F.Name, arr)
}

// reading is a message heard just after an instruction.
type reading struct {
	p    *model.Pilot
	q    *nlu.Parsed
	o    *traffic.Track // nil without radar contact
	leg  string         // leg of the circuit the aircraft is on
	echo bool           // it may repeat the instruction: recent, and not a request
	age  time.Duration  // since the instruction
}

// readings tells, for each kind of instruction, whether the message repeats it.
var readings = map[string]func(*Engine, *reading) bool{
	"regime": func(_ *Engine, r *reading) bool {
		return r.echo && (oneOf(r.q.Intent, "regime", "ifr", "level") || r.q.Intent == "squawking" && strings.Contains(r.q.Norm, r.p.Code))
	},
	"startup": func(_ *Engine, r *reading) bool { return r.echo && oneOf(r.q.Intent, "startup", "altimeter", "wind") },
	"taxi":    (*Engine).readsTaxi,
	"hold": func(_ *Engine, r *reading) bool {
		return r.echo && (oneOf(r.q.Intent, "ready", "ack") && !strings.Contains(r.q.Norm, "ready") || r.q.Intent == "crossrwy" && strings.Contains(r.p.Last, "cross runway"))
	},
	"lineup": func(_ *Engine, r *reading) bool { return r.echo && r.q.Intent == "lineup" },
	// "Taking off", "rolling", "cleared for takeoff": same meaning after the clearance.
	"takeoff": func(_ *Engine, r *reading) bool {
		return oneOf(r.q.Intent, "takeoff", "ready", "lineup") && !r.q.Request
	},
	"join": (*Engine).readsJoin,
	"land": func(_ *Engine, r *reading) bool {
		return r.echo && oneOf(r.q.Intent, "landing", "final", "inbound") && (r.q.Kind == "" || r.q.Kind == cmpKind(r.p.Kind))
	},
	"goaround": func(_ *Engine, r *reading) bool {
		return r.q.Intent == "goaround" || r.echo && oneOf(r.q.Intent, "downwind", "position", "ack") && r.leg != "downwind"
	},
	"vector": func(_ *Engine, r *reading) bool { return r.echo && oneOf(r.q.Intent, "vectors", "heading", "final") },
}

func oneOf(s string, l ...string) bool { return slices.Contains(l, s) }

// readsBack is true if the message correctly repeats the last instruction: the
// controller stays silent.
func (e *Engine) readsBack(p *model.Pilot, q *nlu.Parsed) bool {
	r := &reading{p: p, q: q, o: e.Track(p), age: e.Now().Sub(p.LastAt)}
	if r.o != nil && p.Rwy != "" {
		r.leg, _ = r.o.Leg(e.F, p.Rwy)
	}
	if q.Runway != "" && q.Runway == p.LastRwy && reOnlyRwy.MatchString(q.Norm) {
		return true // runway alone, correctly read back
	}
	r.echo = r.age < config.Talk.Answer && !q.Request
	if e.atVia(r) && !desk.ReWill.MatchString(q.Norm) {
		return false // real report, even right after the instruction
	}
	if r.echo && readsDetails(p, q) {
		return true
	}
	repeats := readings[p.LastKind]
	return repeats != nil && repeats(e, r)
}

// readsDetails: pressure or wind repeated with the instruction, or local instructions.
func readsDetails(p *model.Pilot, q *nlu.Parsed) bool {
	return oneOf(q.Intent, "altimeter", "wind") || q.Intent == "local" && q.Local != "" && oneOf(p.LastKind, "local", "join", "taxi")
}

// atVia: the pilot names the assigned entry point, and they are close to it.
func (e *Engine) atVia(r *reading) bool {
	return r.q.Point != "" && r.q.Point == r.p.Via && r.o != nil && r.o.Pos.Sub(e.F.Point(r.p.Via).Pos).Len() < config.Circuit.Reached
}

func (e *Engine) readsTaxi(r *reading) bool {
	atHold := r.o != nil && r.o.Pos.Sub(e.HoldPos(r.p, r.p.Rwy)).Len() < config.Taxi.AtHold
	switch r.q.Intent {
	case "taxi", "taxiback", "altimeter", "crossrwy":
		return r.echo
	case "squawking":
		return r.echo && strings.Contains(r.q.Norm, r.p.Code)
	case "ready", "position":
		return r.echo && !strings.Contains(r.q.Norm, "ready") && !atHold
	}
	return false
}

func (e *Engine) readsJoin(r *reading) bool {
	switch r.q.Intent {
	case "inbound", "landing", "overhead", "position":
		return r.echo && r.age < config.Talk.EchoSure
	case "downwind", "base", "final":
		return r.echo && (r.o != nil && r.leg != r.q.Intent || desk.ReWill.MatchString(r.q.Norm))
	case "initial":
		return r.echo && desk.ReWill.MatchString(r.q.Norm)
	}
	return false
}

var reOnlyRwy = phrase.RegexpMust(`^runway \d+$`)
