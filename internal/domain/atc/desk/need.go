package desk

import (
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Need tells which position handles a request, or "" if all of them can.
func (e *Radio) Need(p *model.Pilot, q nlu.Parsed) string {
	o := e.Track(p)
	ground := onGround(p, o)
	parked := ground && (p.Phase == model.PhNew || p.Phase == model.PhStart) && (o == nil || !o.OnRunway(e.F) && o.Pos.Sub(e.HoldPos(p, e.Dep(p))).Len() > config.Taxi.AwayFromHold)
	far := o != nil && o.Pos.Sub(e.F.Center()).Len() > config.Circuit.Far
	switch q.Intent {
	case "slowed":
		return ""
	case "vacated":
		if ground && (o == nil || !o.OnRunway(e.F) || !q.Request) {
			return station.Ground // on the runway, the position in contact gives the exit
		}
	case "regime", "startup", "taxi", "taxiback", "progressive":
		if ground {
			return station.Ground
		}
	case "ifr", "cancelifr":
		if ground {
			return station.Ground
		}
		if q.Intent == "ifr" {
			return station.Approach
		}
	case "local", "ready", "lineup", "takeoff", "circuits", "formdep", "intersection", "techstart", "clrcopy", "depkind", "runup":
		return needDeparture(p, q, parked, far)
	case "vectors", "holding", "follow", "navapp", "circling", "rodeo", "lowroute":
		return station.Approach
	default:
		return needArrival(p, q, far)
	}
	return ""
}

// onGround says whether a pilot is on the ground, from their phase when the radar does not
// see them.
func onGround(p *model.Pilot, o *traffic.Track) bool {
	if o != nil {
		return o.Ground
	}
	return p.Phase == model.PhNew || p.Phase == model.PhStart || p.Phase == model.PhTaxi || p.Phase == model.PhHold || p.Phase == model.PhRollout
}

// needDeparture is Need for a takeoff, a local flight or circuits. parked: has not started
// to taxi; far: more than 20 miles away.
func needDeparture(p *model.Pilot, q nlu.Parsed, parked, far bool) string {
	switch {
	case q.Intent == "local" && q.LocalRec:
		if far {
			return station.Approach
		}
		return ""
	case q.Intent == "local":
		if parked && strings.Contains(q.Norm, "taxi") {
			return station.Ground
		}
		return ""
	case parked || q.Intent == "circuits" && p.Phase == model.PhTaxi:
		return station.Ground
	case q.Intent == "techstart" || q.Intent == "clrcopy" || q.Intent == "depkind" || q.Intent == "runup":
		return ""
	}
	return station.Tower
}

// needArrival is Need for a flight that comes to land.
func needArrival(p *model.Pilot, q nlu.Parsed, far bool) string {
	switch q.Intent {
	case "sfo", "highkey", "lowkey", "efato", "lowcircuit", "deckland", "extenddw":
		return station.Tower
	case "cancel", "downwind", "base", "final", "initial", "break", "goaround":
		if p.IFR.App == "" || p.Svc != station.Approach {
			return station.Tower
		}
	case "landing", "inbound", "overhead", "crossing", "position":
		if q.Intent == "landing" && (p.Phase == model.PhPattern || p.Phase == model.PhCleared) {
			return station.Tower
		}
		if far {
			return station.Approach
		}
	}
	return ""
}
