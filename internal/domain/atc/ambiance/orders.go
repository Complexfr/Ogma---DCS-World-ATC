package ambiance

import (
	"math"
	"slices"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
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

// iaTraffic moves AI aircraft out of the way when you have priority, then releases them.
func (e *Orders) IaTraffic() {
	p := e.Pilots["own"]
	if e.Order == nil || p == nil {
		return
	}
	o, now := e.Track(p), e.Now()
	if o == nil {
		return
	}
	urgent := p.Phase == model.PhInbound || p.Phase == model.PhPattern || p.Phase == model.PhCleared || p.IFR.App != ""
	near := o.Pos.Sub(e.F.Center()).Len() < 12*geo.Nm
	wait := o.Ground && (p.Phase == model.PhHold || p.Phase == model.PhLineup || p.Phase == model.PhTakeoff)
	if e.IaHolds == nil {
		e.IaHolds = map[string]desk.IaHold{}
	}
	if !wait && !(urgent && near && !o.Ground) {
		for id, h := range e.IaHolds {
			if p.Phase == model.PhRollout && o.OnRunway(e.F) {
				return
			}
			delete(e.IaHolds, id)
			e.Order("go", h.Name)
			e.iaSay(h.Call, "resume approach", "resuming approach")
			return // one at a time
		}
		return
	}
	for id, h := range e.IaHolds {
		if now.Sub(h.At) > 5*time.Minute { // the mission already released it
			delete(e.IaHolds, id)
		}
	}
	if wait && now.Sub(p.LastAt) < 5*time.Second || len(e.IaHolds) >= 3 || now.Sub(e.iaAt) < 8*time.Second {
		return
	}
	for _, t := range e.Others(p) {
		if _, ok := e.IaHolds[t.ID]; ok || t.Ground || t.Pilot == "" || model.Helo(t.Type) || t.GS < 80 || t.Agl(e.F) < 700 || e.SideOf(t) == "hostile" || e.heldBy(t) || e.Human != nil && e.Human(t) {
			continue
		}
		leg, d := t.Leg(e.F, p.Rwy)
		if leg == "" || d < 3*geo.Nm {
			continue
		}
		if wait && t.Eta(d) > 240 {
			continue
		}
		if !wait {
			mine := o.Pos.Sub(e.F.Center()).Len()
			if _, x := o.Leg(e.F, p.Rwy); x > 0 {
				mine = x
			}
			if s := t.Eta(d) - o.Eta(mine); math.Abs(s) > 90 {
				continue
			}
		}
		c := e.Banter.chatCall(t)
		e.IaHolds[t.ID], e.iaAt = desk.IaHold{Name: t.Pilot, Call: c, At: now}, now
		e.Order("hold", t.Pilot)
		e.iaSay(c, "orbit present position, priority traffic", "orbiting present position")
		return
	}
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
