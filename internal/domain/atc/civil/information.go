package civil

import (
	"math"
	"slices"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Information runs the flight information service. It gives no clearance, no heading and no
// level: the pilot hears about another aircraft only if it is in the way, or on request.
type Information struct {
	*desk.Desk
	Transponder *flightdata.Transponder
	Regimes     *Regimes
}

// Ask sends a pilot who talks to another position to the flight information service.
func (e *Information) Ask(p *model.Pilot, q nlu.Parsed) {
	o := e.Track(p)
	pos, alt := geo.Vec{}, 0.0
	if o != nil {
		pos, alt = o.Pos, o.AltFt
	}
	p.Home, p.Aside = station.Info, nil
	if p.Zone != nil && p.Zone.Drawn && station.EnRoute(p.Svc) {
		p.Aside = p.Zone // another service than that of the sector
	}
	to := e.ChargeAt(p, pos, alt)
	if to.Svc != station.Info {
		to = desk.Charge{Zone: geo.ZoneOf[e.F], Svc: station.Info}
	}
	if to.Zone.Old {
		p.Home = ""
		e.Say(p, "", "", "unable, no flight information service in this area")
		return
	}
	contact := e.Contact(p, to.Zone.Station(to.Svc), e.ZoneFreqs(to.Zone, to.Svc))
	p.IFR.On, p.Reg, p.Rule = false, station.CAG, station.Visual
	if o != nil && o.Ground || o == nil && p.Phase == model.PhNew {
		e.Say(p, "", "", "roger, when airborne and clear of the zone %s", contact)
		return
	}
	p.Want = &nlu.Parsed{Intent: "fis", Score: 1, Request: true, Norm: "flight information service"}
	e.Pass(p, to)
	p.Home = station.Info
	e.Say(p, "contact", "", "roger, %s", contact)
}

// Heard handles a message to the flight information service. False: the reply common to all
// stations will do.
func (e *Information) Heard(p *model.Pilot, q nlu.Parsed) bool {
	o := e.Track(p)
	if o != nil && o.Ground {
		return e.Regimes.notAirborne(p, q)
	}
	dest := model.AnyDest(q.Norm, e.F)
	switch q.Intent {
	case "regime", "ifr":
		reg, rule := model.RegimeOf(q.Norm)
		if q.Intent == "ifr" || reg == station.CAM || rule == station.Instrument {
			e.toControl(p, q, reg)
			return true
		}
		e.serve(p)
	case "hello", "airborne", "position", "fis", "follow":
		e.serve(p)
	case "trafficq":
		e.Say(p, "", "", "%s", e.around(p, o))
	case "level", "orbit", "holding":
		e.Say(p, "", "", "at your discretion, flight information service only, maintain V M C")
	case "cancelifr":
		e.Say(p, "", "", "roger")
	case "leave":
		if p.Phase == model.PhLeft && !q.Request {
			return true // final goodbye
		}
		p.Reg, p.Rule, p.Home = "", "", ""
		p.Phase = model.PhLeft
		p.StopIFR(false)
		e.Say(p, "", "", "flight information service terminated, %sfrequency change approved, good day", e.Regimes.SquawkVFR(p))
	case "vectors", "landing", "overhead", "initial", "final", "downwind", "base", "crossing", "inbound":
		e.Regimes.backToField(p, q, dest)
	default:
		return false
	}
	return true
}

// toControl hands a pilot who wants instrument or military flight to the unit that gives
// clearances.
func (e *Information) toControl(p *model.Pilot, q nlu.Parsed, reg string) {
	if reg == "" {
		reg = station.CAG
	}
	words := strings.ToLower(reg)
	if q.Intent == "ifr" {
		words += " ifr"
	}
	p.Home = ""
	e.Regimes.regimeAs(p, q, q.Norm+" "+words)
}

// serve opens the service on the first call, then only acknowledges.
func (e *Information) serve(p *model.Pilot) {
	if p.IFR.On {
		e.toControl(p, nlu.Parsed{Intent: "ifr", Score: 1, Request: true}, "")
		return
	}
	if p.Phase == model.PhEnroute && p.Served == p.Zone {
		e.Say(p, "", "", "roger")
		return
	}
	p.StopIFR(true)
	p.Reg, p.Rule, p.Served = station.CAG, station.Visual, p.Zone
	p.Phase, p.Pending, p.Vector, p.Via = model.PhEnroute, "", false, ""
	code, sq := p.Code, ""
	e.Transponder.CodeFor(p)
	if code != p.Code && p.Code != "" {
		sq = "squawk " + p.Code + ", "
	}
	e.Say(p, "", "", "%sflight information service, %sreport leaving the frequency", sq, e.QnhText())
}

// around gives the aircraft near this one, the nearest first.
func (e *Information) around(p *model.Pilot, o *traffic.Track) string {
	if !e.Tr.SeesOthers || o == nil {
		return "traffic information not available, maintain own lookout"
	}
	away := func(t *traffic.Track) float64 { return t.Pos.Sub(o.Pos).Len() }
	l := slices.DeleteFunc(e.Others(p), func(t *traffic.Track) bool {
		return t.Ground || away(t) > config.Information.Around || math.Abs(t.AltFt-o.AltFt) > config.Information.Altitude
	})
	if len(l) == 0 {
		return "no reported traffic"
	}
	slices.SortFunc(l, func(a, b *traffic.Track) int { return int(away(a) - away(b)) })
	var s []string
	for _, t := range l[:min(len(l), config.Information.Listed)] {
		s = append(s, e.TrafficText(o, t)+", "+t.Kind().Spoken)
	}
	return strings.Join(s, ", ")
}
