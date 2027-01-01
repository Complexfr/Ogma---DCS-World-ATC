// Package tower runs the airfield: ground, runway, vectors, closed runways, diversions.
package tower

import (
	"regexp"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

var ReBomb = regexp.MustCompile(`(?i)bombs?\.|mk[-_ ]?8[1-4]|gbu|fab[-_ ]?\d|kab|betab|durandal|bap[-_ ]?100|samp|jdam|blu-?1`)

// ClosedTick tracks occupied runways and warns the pilots concerned.
func (e *Strips) ClosedTick() {
	now := e.Now()
	for _, s := range e.F.Strips {
		if t, why := e.stuck(s); t != nil {
			e.CloseRwy(s, desk.Closure{Why: why, Seen: now})
		}
	}
	for s, c := range e.Air.Shut {
		if !c.Until.IsZero() && now.After(c.Until) || c.Until.IsZero() && now.Sub(c.Seen) > config.Runway.ClearAfter {
			delete(e.Air.Shut, s)
		}
	}
	c := e.Shut(e.F)
	for _, p := range e.Pilots {
		o := e.Track(p)
		if !usesRunway(p) || o == nil || desk.HeloPad(e.F, o) {
			continue
		}
		if c == nil {
			e.reopened(p, o)
		} else if now.Sub(p.LastAt) >= config.Talk.Breath {
			e.warnClosed(p, o, c)
		}
	}
}

// usesRunway says whether a pilot talks to the airfield about a runway.
func usesRunway(p *model.Pilot) bool {
	return p.Contacted && p.Rwy != "" && (p.Svc == "" || p.Svc == station.Tower || p.Svc == station.Approach || p.Svc == station.Ground)
}

// reopened tells a pilot who was warned that the runway is open again.
func (e *Strips) reopened(p *model.Pilot, o *traffic.Track) {
	if p.Told["shut"].IsZero() {
		return
	}
	delete(p.Told, "shut")
	switch {
	case p.Phase == model.PhLeft || p.Phase == model.PhEnroute:
	case o.Ground:
		e.Say(p, "", p.Rwy, "runway %s open, %s", p.Rwy, e.ReadyCall(p))
	default:
		e.Say(p, "", p.Rwy, "runway %s open, resume approach, %sreport 5 mile final", p.Rwy, e.WindText())
	}
}

// warnClosed tells a pilot once that the runway is closed, and stops what they were doing.
func (e *Strips) warnClosed(p *model.Pilot, o *traffic.Track, c *desk.Closure) {
	now, untold := e.Now(), p.Told["shut"].IsZero()
	switch p.Phase {
	case model.PhPattern, model.PhCleared, model.PhInbound:
		if o.Ground {
			return // already landed
		}
		l, d := o.Leg(e.F, p.Rwy)
		if l == "final" && d < config.Runway.GoAroundFrom && (p.GaAt.IsZero() || now.Sub(p.GaAt) > config.Runway.GoAroundEvery) {
			p.Told["shut"] = now
			p.IFR.Talk = false
			e.Runway.GoAround(p, "runway closed, "+c.Why+" on the runway, ")
		} else if untold {
			e.closedArr(p, o, c)
		}
	case model.PhTaxi, model.PhHold, model.PhLineup:
		if untold {
			e.closedDep(p, o, c)
		}
	case model.PhTakeoff:
		if o.Ground && o.GS < 60 && untold {
			p.Told["shut"] = now
			p.Phase, p.Pending = model.PhHold, ""
			e.Say(p, "hold", p.Rwy, "cancel takeoff, I say again cancel takeoff, runway %s closed, %s on the runway", p.Rwy, c.Why)
		}
	}
}

// stuck looks for what has been blocking the runway for two minutes.
func (e *Strips) stuck(s *geo.Airfield) (*traffic.Track, string) {
	now := e.Now()
	look := func(t *traffic.Track, why string, wait time.Duration) bool {
		x := *t
		x.Pos = s.Local(e.F.Geo(t.Pos))
		x.Ground = true
		if !t.Land && !t.Ground || t.GS > 2 || !x.OnRunway(s) {
			t.StuckAt = time.Time{}
			return false
		}
		if t.StuckAt.IsZero() {
			t.StuckAt = now
		}
		return now.Sub(t.StuckAt) > wait
	}
	hold := e.Holder()
	for _, t := range e.Tr.List() {
		if t == hold || e.PeerIn(t, model.PhLineup, model.PhTakeoff, model.PhRollout) || aircraft.Of(t.Type).Helicopter {
			continue
		}
		// Near a runway end, an aircraft may be waiting for its departure.
		wait := config.Runway.WreckEdge
		if d, _ := s.Rel(s.RwyA, s.Local(e.F.Geo(t.Pos))); -d < 300 || -d > s.Length-300 {
			wait = config.Runway.WreckMiddle
		}
		if look(t, model.ShutWreck, wait) {
			return t, model.ShutWreck
		}
	}
	for _, t := range e.Tr.Ships {
		if t.Land && look(t, model.ShutCar, config.Runway.VehicleSeen) {
			return t, model.ShutCar
		}
	}
	return nil, ""
}

// other looks for another open runway at the same airfield.
func (e *Strips) openStrip() *geo.Airfield {
	for _, s := range e.F.Strips {
		if s != e.F && e.Shut(s) == nil && s.Length > 1000 {
			return s
		}
	}
	return nil
}

func (e *Strips) closedArr(p *model.Pilot, o *traffic.Track, c *desk.Closure) {
	was, why := p.Rwy, ""
	if was == "" {
		was, _ = e.Runways()
	}
	why = c.Text(e.State, was)
	p.StopIFR(true)
	p.Pending, p.Vector, p.Via = "", false, ""
	if s := e.openStrip(); s != nil && !strings.EqualFold(e.Force, was) {
		e.SetStrip(s)
		p.Rwy, _ = e.Runways()
		p.Phase = model.PhInbound
		e.Say(p, "join", p.Rwy, "%s, expect runway %s, report ready to join", why, p.Rwy)
		return
	}
	p.Rwy, p.Phase = was, model.PhInbound
	p.Told["shut"] = e.Now()
	f, _ := e.Diverts.Divert(o, e.F.Main())
	v := e.FieldPos(f).Sub(o.Pos)
	e.Say(p, "", was, "%s, alternate %s, heading %s, %s, say intentions, hold or divert", why, f.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
}

func (e *Strips) closedDep(p *model.Pilot, o *traffic.Track, c *desk.Closure) {
	was := p.Rwy
	if was == "" {
		_, was = e.Runways()
	}
	why := c.Text(e.State, was)
	if s := e.openStrip(); s != nil && !strings.EqualFold(e.Force, was) {
		e.SetStrip(s)
		_, p.Rwy = e.Runways()
		p.Phase, p.Pending = model.PhTaxi, ""
		e.Say(p, "taxi", p.Rwy, "%s, new departure runway %s, taxi to %s", why, p.Rwy, e.Ground.TaxiRoute(p))
		return
	}
	p.Rwy, p.Pending = was, ""
	p.Told["shut"] = e.Now()
	if p.Phase == model.PhLineup || o != nil && o.OnRunway(e.F) {
		p.Phase = model.PhHold
		e.Say(p, "", "", "%s, vacate the runway, hold position when clear", why)
		return
	}
	if p.Phase == model.PhTaxi || p.Phase == model.PhHold {
		p.Phase = model.PhHold
		e.Say(p, "", "", "%s, hold position, I will call you", why)
		return
	}
	e.Say(p, "", "", "%s, remain on stand, I will call you", why)
}

// reWaiting: "hold", answer to "say intentions, hold or divert".
var reWaiting = regexp.MustCompile(`^(?:roger |okay |ok )?(?:we |i |we'?ll |i'?ll |we are |i am |i'm |will |can |going to |prefer to )*(?:hold|holding|wait|waiting|orbit|orbiting|stand by|standing by)(?: (?:here|present position|for now|overhead|for runway|please))?$`)

// Waits: the pilot chooses to wait for the runway to reopen.
func (e *Strips) Waits(p *model.Pilot, q nlu.Parsed) bool {
	o := e.Track(p)
	if o == nil || o.Ground || p.Told["shut"].IsZero() || e.Shut(e.F) == nil || q.Intent != "standby" && !reWaiting.MatchString(q.Norm) {
		return false
	}
	p.Phase, p.Misses = model.PhInbound, 0
	e.Say(p, "", "", "roger, hold clear of runway %s, I will call you", p.Rwy)
	return true
}

// Closed runs before a runway request: true if the closure answers it.
func (e *Strips) Closed(p *model.Pilot, q nlu.Parsed, o *traffic.Track) bool {
	c := e.Shut(e.F)
	if c == nil || desk.HeloPad(e.F, o) || o != nil && aircraft.Of(o.Type).Helicopter {
		return false
	}
	flying := o != nil && !o.Ground
	switch q.Intent {
	case "startup", "taxi", "ready", "takeoff", "lineup":
		if flying {
			return false
		}
		e.refuseDeparture(p, q, o, c)
	case "circuits":
		if flying {
			e.closedArr(p, o, c)
		} else {
			e.refuseDeparture(p, q, o, c)
		}
	case "inbound", "vectors", "ifr", "landing", "final", "base", "downwind", "overhead", "initial", "break":
		if !flying || q.Intent == "ifr" && !arrivalPhase(p) {
			return false
		}
		e.refuseArrival(p, o, c)
	default:
		return false
	}
	return true
}

// arrivalPhase says whether a pilot comes to land, or has not said anything yet.
func arrivalPhase(p *model.Pilot) bool {
	return p.Phase == model.PhInbound || p.Phase == model.PhPattern || p.Phase == model.PhCleared || p.Phase == model.PhNew
}

// refuseDeparture keeps an aircraft on the ground, short of the closed runway.
func (e *Strips) refuseDeparture(p *model.Pilot, q nlu.Parsed, o *traffic.Track, c *desk.Closure) {
	if p.Rwy == "" {
		_, p.Rwy = e.Runways()
	}
	if q.Intent == "ready" || q.Intent == "takeoff" || q.Intent == "lineup" {
		p.Phase = model.PhHold
	}
	e.closedDep(p, o, c)
}

// refuseArrival sends an aircraft on short final around, and tells the others to wait.
func (e *Strips) refuseArrival(p *model.Pilot, o *traffic.Track, c *desk.Closure) {
	if l, d := o.Leg(e.F, p.Rwy); p.Rwy != "" && l == "final" && d < config.Runway.GoAroundFrom {
		p.Told["shut"] = e.Now()
		e.Runway.GoAround(p, "runway closed, "+c.Why+" on the runway, ")
		return
	}
	e.closedArr(p, o, c)
}
