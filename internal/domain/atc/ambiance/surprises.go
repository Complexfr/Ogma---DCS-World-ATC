package ambiance

import (
	rand "math/rand/v2"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/atc/tower"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Surprises invents emergencies and closed runways.
type Surprises struct {
	*desk.Desk
	Diverts *tower.Diverts
	Banter  *Banter
	Tasks   *tactical.Tasks

	Surprise bool          // surprises
	Often    time.Duration // average wait between two surprises
}

// SurpriseEvery gives the average wait that was set, twenty minutes by default.
func SurpriseEvery(minutes int) time.Duration {
	if minutes < 5 || minutes > 120 {
		minutes = 20
	}
	return time.Duration(minutes) * time.Minute
}

// surpriseLater draws the next due time around the wait that was set.
func (e *Surprises) surpriseLater() time.Time {
	return e.Now().Add(time.Duration(float64(e.Often) * (0.5 + rand.Float64())))
}

// SurpriseTick runs the surprise in progress, or triggers one.
func (e *Surprises) SurpriseTick() {
	s, now := &e.Air.Sur, e.Now()
	if s.Kind != "" {
		if s.Strip == e.F && (!e.Surprise || now.After(s.Until) || e.realTraffic()) {
			e.surpriseOver(false)
		} else if s.Strip == e.F && now.After(s.From) && e.Shut(s.Strip) == nil {
			e.CloseRwy(s.Strip, desk.Closure{Why: s.Why, Until: s.Until})
		}
		return
	}
	if !e.Surprise {
		s.Next = time.Time{}
		return
	}
	if s.Next.IsZero() || s.Next.Sub(now) > 2*e.Often {
		s.Next = e.surpriseLater()
	}
	if now.Before(s.Next) {
		return
	}
	if p := e.Surprisable(); p != nil {
		e.SurpriseStart(p, []string{"detresse", "detresse", "piste", "piste", "ferme"}[rand.IntN(5)])
	}
}

// Surprisable looks for a pilot the surprise would bother without endangering them.
func (e *Surprises) Surprisable() *model.Pilot {
	if e.Shut(e.F) != nil || e.Did != nil || e.Tasks.Mission != nil || e.realTraffic() {
		return nil
	}
	for _, x := range append([]*desk.State{e.State}, e.Peers...) {
		if x.F.Main() != e.F.Main() {
			continue
		}
		for _, p := range x.Pilots {
			if e.delicate(x, p) {
				return nil
			}
		}
	}
	for _, p := range e.Pilots {
		if e.available(p) {
			return p
		}
	}
	return nil
}

// delicate says whether a pilot of x is on short final, on the runway, under guidance or
// in an emergency: nobody may be when a surprise starts.
func (e *Surprises) delicate(x *desk.State, p *model.Pilot) bool {
	o := x.Track(p)
	if o == nil {
		return false
	}
	if p.IFR.Talk || p.Phase == model.PhTakeoff || p.Phase == model.PhLineup || o.OnRunway(x.F) || !p.UrgentAt.IsZero() && e.Now().Sub(p.UrgentAt) < config.Surprises.AfterEmergency {
		return true
	}
	leg, d := o.Leg(x.F, p.Rwy)
	return leg == "final" && d < config.Surprises.ShortFinal
}

// available says whether a pilot, in contact with the airfield, is taxiing or arriving.
func (e *Surprises) available(p *model.Pilot) bool {
	o := e.Track(p)
	if o == nil || aircraft.Of(o.Type).Helicopter || !p.Contacted || p.Svc != "" && p.Svc != station.Tower && p.Svc != station.Approach && p.Svc != station.Ground || e.Now().Sub(p.LastAt) < config.Surprises.AfterTalk {
		return false
	}
	switch p.Phase {
	case model.PhInbound, model.PhPattern, model.PhCleared:
		return !o.Ground && o.Pos.Sub(e.F.Center()).Len() < config.Surprises.Around
	case model.PhTaxi, model.PhHold:
		return o.Ground
	}
	return false
}

// realTraffic: a very real aircraft is landing or taking off, the fiction steps aside.
func (e *Surprises) realTraffic() bool {
	for _, t := range e.Tr.List() {
		if t.OnRunway(e.F) && t.GS > 15 {
			return true
		}
		for _, r := range []string{e.F.RwyA, e.F.RwyB} {
			if leg, d := t.Leg(e.F, r); leg == "final" && d < config.Surprises.RealTraffic {
				return true
			}
		}
	}
	return false
}

func (e *Surprises) SurpriseStart(p *model.Pilot, kind string) {
	s, now := &e.Air.Sur, e.Now()
	o := e.Track(p)
	if kind == "ferme" { // the diversion must stay short
		if o.Ground {
			kind = "piste"
		} else if _, d := e.Diverts.Divert(o, e.F.Main()); d > config.Surprises.DivertMax {
			kind = "piste"
		}
	}
	*s = desk.Surprise{Kind: kind, Strip: e.F, From: now}
	switch kind {
	case "piste":
		s.Why = []string{model.ShutTrash, model.ShutCar, model.ShutWreck}[rand.IntN(3)]
		s.Until = now.Add(time.Duration(3+rand.IntN(4)) * time.Minute)
	case "ferme":
		s.Why = model.ShutWork
		s.Until = now.Add(config.Surprises.FieldShut)
	case "detresse":
		s.Why, s.From = model.ShutMayday, now.Add(config.Surprises.MaydayIn)
		s.Until = now.Add(time.Duration(200+rand.IntN(100)) * time.Second)
		s.Call = e.Banter.chatCall(&traffic.Track{ID: "imprévu" + now.String()})
		rwy, _ := e.Runways()
		v := geo.DirVec(rand.Float64() * 360).Mul((10 + 6*rand.Float64()) * geo.Nm)
		what := []string{"engine failure", "hydraulic failure", "electrical failure", "fire warning light"}[rand.IntN(4)]
		at := phrase.Miles(v.Len()) + " " + phrase.Cardinal(v.Hdg())
		e.invent(p, s.Call, "mayday mayday mayday, "+s.Call+", "+what+", "+at+", request immediate landing",
			"roger mayday, runway "+rwy+", "+e.WindText()+"cleared to land, emergency services standing by",
			"cleared to land runway "+rwy+", "+s.Call)
	}
}

// Urgent: the pilot has a real problem, the fiction stops at once.
func (e *Surprises) Urgent(p *model.Pilot) {
	p.UrgentAt = e.Now()
	e.surpriseOver(true)
}

// surpriseOver reopens the runway.
func (e *Surprises) surpriseOver(quiet bool) {
	s := &e.Air.Sur
	if s.Kind == "" {
		return
	}
	if c := e.Air.Shut[s.Strip]; c != nil && c.Why == s.Why && c.Until.Equal(s.Until) {
		delete(e.Air.Shut, s.Strip)
	}
	if p := e.Pilots["own"]; !quiet && s.Kind == "detresse" && p != nil && e.Now().After(s.From) {
		e.invent(p, s.Call, s.Call+", runway vacated, thank you", "roger, emergency services will meet you", "")
	}
	*s = desk.Surprise{Next: e.surpriseLater()}
}

// invent plays an exchange with an invented aircraft, wherever the player is.
func (e *Surprises) invent(p *model.Pilot, call, first, atc, last string) {
	q := *p
	if q.Svc == "" {
		q.Svc = station.Tower
	}
	k := &model.Talk{F: e.F, Svc: q.Svc, At: e.Now()}
	v := model.ClearVoices[phrase.Hash(call)%len(model.ClearVoices)]
	add := func(who, text string, pilot bool, voice int) {
		if text != "" {
			k.Lines = append(k.Lines, e.Banter.LineOf(k.Svc, who, call, text, pilot, voice))
		}
	}
	add(call, first, true, v)
	add(e.F.Name+" "+station.Names[q.Svc], call+", "+atc, false, e.SeatVoice(&q))
	add(call, last, true, v)
	e.Banter.Talks = append(e.Banter.Talks, k)
}
