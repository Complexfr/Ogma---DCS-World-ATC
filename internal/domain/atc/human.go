package atc

import (
	rand "math/rand/v2"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/traffic"
)

// relieve changes the controller of a position when their shift ends, outside any
// delicate moment, and the new one introduces themselves.
func (e *Engine) relieve(p *model.Pilot, o *traffic.Track, quiet bool) {
	if !e.Relief || !p.Greeted {
		return
	}
	k, now := desk.SeatKey(e.State, p.Svc), e.Now()
	s := e.Air.Shifts[k]
	long := func() time.Time { return now.Add(time.Duration(30+rand.IntN(25)) * time.Minute) }
	if s == nil {
		if e.Air.Shifts == nil {
			e.Air.Shifts = map[string]*desk.Shift{}
		}
		e.Air.Shifts[k] = &desk.Shift{At: long()}
		return
	}
	if now.Before(s.At) {
		return
	}
	switch p.Phase {
	case model.PhCleared, model.PhTakeoff, model.PhLineup, model.PhRollout:
		return
	}
	if !quiet || p.IFR.Talk || p.Pending != "" || p.LastKind != "" && now.Sub(p.LastAt) < config.Talk.Answer {
		return
	}
	if o != nil && !o.Ground && p.Rwy != "" {
		if l, _ := o.Leg(e.F, p.Rwy); l == "final" || l == "base" {
			return
		}
	}
	s.N, s.At = s.N+1, long()
	if now.Sub(p.TalkAt) > config.Human.Unnoticed {
		return // nobody is talking: the shift change goes unnoticed
	}
	what := "go ahead with your requests"
	switch p.Phase {
	case model.PhInbound, model.PhPattern:
		if p.Rwy != "" {
			what = "continue for runway " + p.Rwy
		}
	case model.PhTaxi:
		what = "continue taxi"
	case model.PhHold:
		what = e.ReadyCall(p)
	}
	e.Say(p, "", "", "new controller on this frequency, I have your details, %s", what)
}
