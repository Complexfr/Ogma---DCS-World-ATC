package tower

import (
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Ground gives the taxi routes and the runway crossings.
type Ground struct {
	*desk.Desk
	Transponder *flightdata.Transponder
	Slotter     *flightdata.Slotter
	Plans       *flightdata.Plans
	Runway      *Runway
}

func (e *Ground) Taxi(p *model.Pilot, q nlu.Parsed) {
	e.PickDep(p, q)
	e.Plans.PlanGreet(p)
	p.Phase, p.Pending = model.PhTaxi, ""
	if o := e.Track(p); o != nil {
		if o.OnRunway(e.F) {
			p.Phase = model.PhHold
			e.Say(p, "hold", p.Rwy, "you are on the runway, hold position, report ready for departure")
			return
		}
	}
	e.VfrNotice(p, false)
	e.Say(p, "taxi", p.Rwy, "taxi to %s, %s%s%s%s%s", e.TaxiRoute(p), e.QnhText(), e.Transponder.GroundCode(p), e.Plans.DepartQueue(p), e.Slotter.DepSlot(p, config.Slots.AskTaxi), e.Handoff(p, station.Tower, e.ReadyCall(p))+e.Runway.WhenReady(p))
}

func (e *Ground) WantTakeoff(p *model.Pilot, q nlu.Parsed) {
	o := e.Track(p)
	if o != nil && !o.Ground {
		if p.Phase == model.PhTakeoff || p.Phase == model.PhDep {
			p.Phase = model.PhDep
			return
		}
		e.Say(p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	if p.Phase == model.PhTakeoff {
		if q.Request {
			e.Runway.ClearTakeoff(p)
		}
		return
	}
	if p.Rwy == "" || q.Request && q.Runway != "" || q.Circuits {
		e.PickDep(p, q)
	}
	if o != nil && e.atParking(p, o) {
		e.Taxi(p, q)
		return
	}
	why, lineup := e.Runway.TakeoffBlock(p, p.Rwy)
	p.Rush = reRush.MatchString(q.Norm)
	if why == "" {
		e.runwayFree(p, o, lineup)
	} else {
		e.runwayTaken(p, o, why, lineup)
	}
}

// atParking says whether an aircraft that asks to take off must taxi first.
func (e *Ground) atParking(p *model.Pilot, o *traffic.Track) bool {
	return !desk.HeloPad(e.F, o) && !o.OnRunway(e.F) && (p.Phase == model.PhNew || p.Phase == model.PhStart) && o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() > config.Taxi.AwayFromHold
}

// runwayFree clears a takeoff, or lines the aircraft up when that is enough for now.
// lineup: nobody is approaching.
func (e *Ground) runwayFree(p *model.Pilot, o *traffic.Track, lineup bool) {
	switch on := o != nil && o.OnRunway(e.F); {
	case p.Rush, on && !e.Turning(p, o), desk.HeloPad(e.F, o), !lineup: // an arrival is approaching: do not occupy the runway
		e.Runway.ClearTakeoff(p)
	case on:
		p.Phase, p.Pending, p.ClearAt = model.PhLineup, "takeoff", time.Time{} // cleared once lined up
		e.Say(p, "lineup", p.Rwy, "runway %s, line up and wait", p.Rwy)
	default:
		e.Runway.LineUp(p)
	}
}

// runwayTaken makes a takeoff wait, on the runway if lineup allows it.
func (e *Ground) runwayTaken(p *model.Pilot, o *traffic.Track, why string, lineup bool) {
	p.Pending, p.ClearAt = "takeoff", time.Time{}
	switch {
	case o != nil && o.OnRunway(e.F):
		p.Phase = model.PhLineup
		e.Say(p, "hold", p.Rwy, "hold position, traffic %s", why)
	case desk.HeloPad(e.F, o):
		p.Phase = model.PhHold
		e.Say(p, "hold", "", "hold position, traffic %s", why)
	case lineup:
		p.Phase = model.PhLineup
		e.Say(p, "lineup", p.Rwy, "runway %s, line up and wait, traffic %s", p.Rwy, why)
	default:
		p.Phase = model.PhHold
		e.Say(p, "hold", p.Rwy, "hold short runway %s, traffic %s", p.Rwy, why)
	}
}

// reRush: the pilot wants to take off without stopping on the runway.
var reRush = phrase.RegexpMust(`\b(?:immediate\w*|expedit\w*|without delay|no delay|right away|straight away|rolling takeoff|scramble\w*)\b`)

var (
	reRwyClear  = phrase.RegexpMust(`\brunway (?:\w+ ){0,3}?(?:is |looks |appears |seems )?(?:all |now |completely |totally )*(?:clear(?:ed)?|empty|free)\b|\b(?:no ?(?:body|one|1)|nothing|no (?:other )?(?:traffic|aircraft|planes?|sukhois?)) (?:is )?(?:on|at) (?:the |this |that |your )?(?:active )?runway\b|\b(?:empty|free|clear) runway\b`)
	reNotClear  = phrase.RegexpMust(`\b(?:if|when|until|once) (?:the |that )?(?:active )?runway\b|\bnot (?:clear(?:ed)?|free|empty)\b|\bclear(?:ed)? (?:of|to|for)\b|\bvacat|\brunway \w+ clear(?:ed)? (?:of|to|for)\b`)
	reAskClear  = phrase.RegexpMust(`\b(?:is|confirm|verify|check) (?:that )?(?:the )?(?:active )?runway\b|\bis there\b`)
	reWillClear = phrase.RegexpMust(`\breport\b`)
	reTrafOnly  = phrase.RegexpMust(`\bclear(?:ed)? of (?:all |any )?traffic\b`)
)

// RunwayClear: the pilot says the runway is clear while ATC is holding them for an
// aircraft stopped on it. They can see it, ATC believes them; an aircraft that
// moves, or that ATC controls, always counts.
func (e *Ground) RunwayClear(p *model.Pilot, q nlu.Parsed) bool {
	o := e.Track(p)
	norm := reTrafOnly.ReplaceAllString(q.Norm, "clear")
	if o == nil || !o.Ground || p.Phase == model.PhRollout || p.Landed || !reRwyClear.MatchString(norm) || reNotClear.MatchString(norm) {
		return false
	}
	p.Contacted = true
	if p.Pending != "takeoff" {
		if reAskClear.MatchString(norm) {
			return false
		}
		e.Say(p, "", "", "roger")
		return true
	}
	if reWillClear.MatchString(norm) {
		return true // readback of "report runway clear"
	}
	if !reAskClear.MatchString(norm) {
		for _, t := range e.Others(p) {
			if t.OnRunway(e.F) && t.GS < 5 {
				if p.Gone == nil {
					p.Gone = map[string]geo.Vec{}
				}
				p.Gone[t.ID] = t.Pos
			}
		}
	}
	q.Intent, q.Score, q.Request = "takeoff", 1, true
	e.WantTakeoff(p, q)
	return true
}
