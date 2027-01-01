package ambiance

import (
	"math"
	"slices"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Orders gives orders to the AI aircraft of DCS.
type Orders struct {
	*desk.Desk
	Banter *Banter

	iaAt time.Time
}

// IaTraffic moves AI aircraft out of the way when you have priority, then releases them.
func (e *Orders) IaTraffic() {
	p := e.Pilots["own"]
	if e.Order == nil || p == nil {
		return
	}
	o := e.Track(p)
	if o == nil {
		return
	}
	if e.IaHolds == nil {
		e.IaHolds = map[string]desk.IaHold{}
	}
	wait := o.Ground && (p.Phase == model.PhHold || p.Phase == model.PhLineup || p.Phase == model.PhTakeoff)
	if !wait && !e.arriving(p, o) {
		e.releaseOne(p, o)
		return
	}
	e.holdOne(p, o, wait)
}

// arriving says whether the player comes to land and is close.
func (e *Orders) arriving(p *model.Pilot, o *traffic.Track) bool {
	urgent := p.Phase == model.PhInbound || p.Phase == model.PhPattern || p.Phase == model.PhCleared || p.IFR.App != ""
	return urgent && !o.Ground && o.Pos.Sub(e.F.Center()).Len() < config.Ambiance.PlayerArriving
}

// releaseOne lets one aircraft on hold resume its approach, once the player has left the runway.
func (e *Orders) releaseOne(p *model.Pilot, o *traffic.Track) {
	for id, h := range e.IaHolds {
		if p.Phase == model.PhRollout && o.OnRunway(e.F) {
			return
		}
		delete(e.IaHolds, id)
		e.Order("go", h.Name)
		e.iaSay(h.Call, "resume approach", "resuming approach")
		return // one at a time
	}
}

// holdOne puts one AI aircraft that bothers the player on hold. wait: the player is on
// the ground, ready to take off; otherwise they come to land.
func (e *Orders) holdOne(p *model.Pilot, o *traffic.Track, wait bool) {
	now := e.Now()
	for id, h := range e.IaHolds {
		if now.Sub(h.At) > config.Ambiance.HoldLife { // the mission already released it
			delete(e.IaHolds, id)
		}
	}
	if wait && now.Sub(p.LastAt) < config.Talk.Quiet || len(e.IaHolds) >= 3 || now.Sub(e.iaAt) < config.Ambiance.OrderEvery {
		return
	}
	for _, t := range e.Others(p) {
		if !e.canHold(t) || !e.inTheWay(p, o, t, wait) {
			continue
		}
		c := e.Banter.chatCall(t)
		e.IaHolds[t.ID], e.iaAt = desk.IaHold{Name: t.Pilot, Call: c, At: now}, now
		e.Order("hold", t.Pilot)
		e.iaSay(c, "orbit present position, priority traffic", "orbiting present position")
		return
	}
}

// canHold says whether an aircraft takes orders and can orbit where it is.
func (e *Orders) canHold(t *traffic.Track) bool {
	if _, ok := e.IaHolds[t.ID]; ok || t.Ground || t.Pilot == "" || aircraft.Of(t.Type).Helicopter || t.GS < 80 || t.Agl(e.F) < 700 {
		return false
	}
	return e.SideOf(t) != "hostile" && !e.heldBy(t) && (e.Human == nil || !e.Human(t))
}

// inTheWay says whether an aircraft in the pattern would use the runway at the same time
// as the player.
func (e *Orders) inTheWay(p *model.Pilot, o, t *traffic.Track, wait bool) bool {
	leg, d := t.Leg(e.F, p.Rwy)
	if leg == "" || d < config.Ambiance.HoldBefore {
		return false
	}
	if wait {
		return t.Eta(d) <= 240
	}
	mine := o.Pos.Sub(e.F.Center()).Len()
	if _, x := o.Leg(e.F, p.Rwy); x > 0 {
		mine = x
	}
	return math.Abs(t.Eta(d)-o.Eta(mine)) <= 90
}

// heldBy: another player is already holding this aircraft.
func (e *Orders) heldBy(t *traffic.Track) bool {
	return slices.ContainsFunc(e.Peers, func(x *desk.State) bool { _, ok := x.IaHolds[t.ID]; return ok && x != e.State })
}

// iaSay plays the exchange on the tower frequency.
func (e *Orders) iaSay(call, atc, reply string) {
	p := e.Pilots["own"]
	q := *p
	q.Svc = station.Tower
	e.Banter.iaLines = append(e.Banter.iaLines, model.Line{Who: e.F.Name + " Tower", Text: call + ", " + atc, Voice: e.SeatVoice(&q)},
		model.Line{Who: call, Text: reply + ", " + call, Pilot: true, Voice: model.ClearVoices[phrase.Hash(call)%len(model.ClearVoices)]})
}
