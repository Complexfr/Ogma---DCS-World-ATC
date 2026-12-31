package atc

import (
	"math"
	"slices"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// ---- AI traffic on hold ----------------------------------------------------------

type iaHold struct {
	name string
	call string
	at   time.Time
}

// iaTraffic moves AI aircraft out of the way when you have priority, then releases them.
func (e *Engine) iaTraffic() {
	p := e.Pilots["own"]
	if e.Order == nil || p == nil {
		return
	}
	o, now := e.track(p), e.Now()
	if o == nil {
		return
	}
	urgent := p.Phase == PhInbound || p.Phase == PhPattern || p.Phase == PhCleared || p.IFR.App != ""
	near := o.Pos.Sub(e.F.Center()).Len() < 12*geo.Nm
	wait := o.Ground && (p.Phase == PhHold || p.Phase == PhLineup || p.Phase == PhTakeoff)
	if e.iaHolds == nil {
		e.iaHolds = map[string]iaHold{}
	}
	if !wait && !(urgent && near && !o.Ground) {
		for id, h := range e.iaHolds {
			if p.Phase == PhRollout && o.OnRunway(e.F) {
				return
			}
			delete(e.iaHolds, id)
			e.Order("go", h.name)
			e.iaSay(h.call, "resume approach", "resuming approach")
			return // one at a time
		}
		return
	}
	for id, h := range e.iaHolds {
		if now.Sub(h.at) > 5*time.Minute { // the mission already released it
			delete(e.iaHolds, id)
		}
	}
	if wait && now.Sub(p.LastAt) < 5*time.Second || len(e.iaHolds) >= 3 || now.Sub(e.iaAt) < 8*time.Second {
		return
	}
	for _, t := range e.Others(p) {
		if _, ok := e.iaHolds[t.ID]; ok || t.Ground || t.Pilot == "" || helo(t.Type) || t.GS < 80 || t.Agl(e.F) < 700 || e.sideOf(t) == "hostile" || e.heldBy(t) || e.Human != nil && e.Human(t) {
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
		c := e.chatCall(t)
		e.iaHolds[t.ID], e.iaAt = iaHold{t.Pilot, c, now}, now
		e.Order("hold", t.Pilot)
		e.iaSay(c, "orbit present position, priority traffic", "orbiting present position")
		return
	}
}

// heldBy: another player is already holding this aircraft.
func (e *Engine) heldBy(t *traffic.Track) bool {
	return slices.ContainsFunc(e.Peers, func(x *Engine) bool { _, ok := x.iaHolds[t.ID]; return ok && x != e })
}

// iaSay plays the exchange on the tower frequency.
func (e *Engine) iaSay(call, atc, reply string) {
	p := e.Pilots["own"]
	q := *p
	q.Svc = station.Tower
	e.iaLines = append(e.iaLines, Line{Who: e.F.Name + " Tower", Text: call + ", " + atc, Voice: e.SeatVoice(&q)},
		Line{Who: call, Text: reply + ", " + call, Pilot: true, Voice: ClearVoices[phrase.Hash(call)%len(ClearVoices)]})
}
