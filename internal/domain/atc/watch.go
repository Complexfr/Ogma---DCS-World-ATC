package atc

import (
	"math"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Tick is called once per second.
func (e *Engine) Tick() {
	now := e.Now()
	e.Tr.Prune(now)
	e.sideTick()
	e.Codes.AuthTick()
	e.Orders.IaTraffic()
	e.Strips.PickStrip()
	e.Surprises.SurpriseTick()
	e.Strips.ClosedTick()
	if len(e.Zones.All()) > 0 {
		p := e.Pilots["own"]
		e.Zones.ZoneWatch(e.Tr.Own, p == nil || now.Sub(p.LastAt) > config.Talk.Quiet)
	}
	for _, p := range e.Pilots {
		if !p.Contacted || p.Phase == model.PhLeft {
			continue
		}
		e.fixTick(p)
		e.pilotTick(p, now)
	}
}

// pilotTick follows one pilot in contact.
func (e *Engine) pilotTick(p *model.Pilot, now time.Time) {
	o := e.Track(p)
	quiet := now.Sub(p.LastAt) > config.Talk.Quiet // let the pilot answer
	if p.Pending == "takeoff" && quiet {
		e.pendingTakeoff(p, o, now)
	}
	if o == nil {
		if p.Pending == "landing" && quiet && e.RunwayBusy(p) == nil {
			e.Runway.Landing(p, true)
		}
		return
	}
	if e.nordoTick(p, o) {
		return
	}
	e.Plans.PlanTick(p, o, quiet)
	e.Slotter.SlotTick(p, o, quiet)
	e.FixTick(p, quiet)
	e.relieve(p, o, quiet)
	e.watch(p, o, quiet)
	e.xpWatch(p, o, quiet)
	e.LowAlert(p, o)
	e.emergencyCode(p, o, quiet)
	e.gearWatch(p, o)
	if !o.Ground && o.Agl(e.F) > 300 && p.Rule != station.Tactical && (p.Phase == model.PhEnroute || o.Pos.Sub(e.F.Center()).Len() < config.Circuit.Far) {
		e.Conflicts(p, o)
	}
}

// pendingTakeoff clears a waiting departure once the runway has been free long enough.
func (e *Engine) pendingTakeoff(p *model.Pilot, o *traffic.Track, now time.Time) {
	why, free := e.Runway.TakeoffBlock(p, p.Rwy)
	if why != "" || p.Phase == model.PhLineup && !e.Aligned(p) {
		p.ClearAt = time.Time{}
	} else if p.ClearAt.IsZero() {
		p.ClearAt = now
	} else if now.Sub(p.ClearAt) > e.Runway.LineWait(p) {
		if p.Phase == model.PhLineup || p.Rush || !free || desk.HeloPad(e.F, o) || o != nil && o.OnRunway(e.F) {
			e.Runway.ClearTakeoff(p)
		} else {
			e.Runway.LineUp(p)
		}
	}
}

// sighting is what the controller sees of an aircraft on this tick.
type sighting struct {
	p     *model.Pilot
	o     *traffic.Track
	quiet bool // the frequency is free to speak
	now   time.Time
	onRwy bool
	away  float64 // distance to the field
}

// watch follows the flight and speaks up when the phase calls for it.
func (e *Engine) watch(p *model.Pilot, o *traffic.Track, quiet bool) {
	now := e.Now()
	// A handoff only binds the next position for the current phase.
	if p.From == station.Approach && (o.Ground || p.Phase == model.PhDep || p.Phase == model.PhLeft) || p.From == station.Ground && !o.Ground {
		p.From = ""
	}
	if p.Phase == model.PhEnroute {
		e.Regimes.RouteWatch(p, o, quiet)
		return
	}
	if e.Instruments.IfrWatch(p, o, quiet) || e.lateForTower(p, o, quiet) {
		return
	}
	if (p.Phase == model.PhPattern || p.Phase == model.PhCleared) && e.Strips.WrongStrip(p, o, quiet) {
		return
	}
	e.Ground.Crossing(p, o)
	e.watchPhase(&sighting{p: p, o: o, quiet: quiet, now: now, onRwy: o.OnRunway(e.F), away: o.Pos.Sub(e.F.Center()).Len()})
}

// watchPhase hands the aircraft to the watch of its phase.
func (e *Engine) watchPhase(s *sighting) {
	switch s.p.Phase {
	case model.PhTaxi, model.PhHold:
		e.watchTaxi(s)
	case model.PhLineup:
		e.watchLineup(s)
	case model.PhTakeoff:
		if !s.o.Ground && s.o.Agl(e.F) > 150 {
			s.p.Phase, s.p.Touched = model.PhDep, false
			if s.p.Circuits {
				s.p.Phase = model.PhPattern
			}
		}
	case model.PhDep:
		e.watchDeparture(s)
	case model.PhInbound:
		e.watchInbound(s)
	case model.PhPattern:
		e.watchPattern(s)
	case model.PhCleared:
		if !e.unsafeFinal(s) && !e.touchdown(s) {
			e.watchClimbOut(s)
		}
	}
}

// lateForTower is true when the pilot should be with the tower: remind them without
// clearing anything.
func (e *Engine) lateForTower(p *model.Pilot, o *traffic.Track, quiet bool) bool {
	radar := p.IFR.App == model.AppRadar
	if !radar && p.Svc != "" && p.Svc != station.Tower && (p.Phase == model.PhPattern || p.Phase == model.PhCleared || p.Phase == model.PhLineup) || p.Svc == station.Ground && !o.Ground {
		if quiet && e.Once(p, "handoff", config.Talk.HandoffEvery) {
			e.Wrong(p, station.Tower)
		}
		return true
	}
	return false
}

// watchTaxi catches wrong turns and runway incursions.
func (e *Engine) watchTaxi(s *sighting) {
	p, o := s.p, s.o
	e.Ground.Strayed(p, o)
	if !o.Ground {
		p.Phase, p.Pending = model.PhDep, ""
		return
	}
	if s.onRwy && !e.Ground.Across(p) && o.GS > 2 && e.Once(p, "incursion", config.Runway.IncursionEvery) {
		p.Phase = model.PhLineup
		if why, _ := e.Runway.TakeoffBlock(p, p.Rwy); why != "" {
			e.Say(p, "", "", "you have entered the runway without clearance, vacate immediately, traffic %s", why)
			p.Phase = model.PhHold
		} else {
			e.Say(p, "hold", p.Rwy, "you have entered the runway without clearance, hold position, report ready for departure")
		}
	}
}

// watchLineup catches a takeoff without clearance.
func (e *Engine) watchLineup(s *sighting) {
	p := s.p
	if s.o.GS > 45 && e.Once(p, "roll", config.Runway.RollEvery) {
		if why, _ := e.Runway.TakeoffBlock(p, p.Rwy); why != "" {
			e.Say(p, "", "", "stop immediately, you are not cleared for takeoff, traffic %s", why)
		} else {
			p.Phase, p.Pending = model.PhTakeoff, ""
			e.Say(p, "", "", "no takeoff clearance was issued, runway is clear, continue")
		}
	}
}

// watchDeparture sends a departing aircraft to the next unit as it moves away.
func (e *Engine) watchDeparture(s *sighting) {
	p := s.p
	if p.IFR.On && p.Svc == station.Tower && s.away > config.Circuit.DepartureHandoff && s.quiet {
		if e.Once(p, "handoff", config.Talk.HandoffEvery) {
			e.Say(p, "contact", "", "%s", e.Handoff(p, station.Approach, ""))
		}
		return
	}
	if s.away > config.Circuit.Area && s.quiet && e.leaveArea(p, s.o) {
		return
	}
	if (p.Reg == "" || p.Svc == "") && s.away > config.Circuit.Gone && s.quiet {
		p.Phase = model.PhLeft
		e.Say(p, "", "", "leaving %s control zone, resume own navigation, frequency change approved, good day", e.F.Name)
	}
}

// leaveArea sends an aircraft far from the field to en-route control or to its
// destination. False if neither concerns it.
func (e *Engine) leaveArea(p *model.Pilot, o *traffic.Track) bool {
	d := p.IFR.Dest
	switch {
	case p.Svc != "" && (p.Reg != "" || e.destinationFar(p, o)):
		e.toEnroute(p, o)
	case p.IFR.On && d == e.F.Main():
		p.Phase = model.PhInbound
	case p.IFR.On && d != nil:
		p.Phase = model.PhLeft
		e.Say(p, "contact", "", "%s, good day", e.Contact(p, d.Name+" Approach", d.Freqs(station.Approach)))
	default:
		return false
	}
	return true
}

// destinationFar: IFR flight to another airfield, still far from it.
func (e *Engine) destinationFar(p *model.Pilot, o *traffic.Track) bool {
	d := p.IFR.Dest
	return p.IFR.On && d != nil && d != e.F.Main() && e.Regimes.ToField(d).Sub(o.Pos).Len() > config.Enroute.OtherField
}

// toEnroute: far from any airfield, the en-route unit for the flight rules takes over.
func (e *Engine) toEnroute(p *model.Pilot, o *traffic.Track) {
	if p.Reg == "" {
		p.Reg = station.CAG
	}
	if p.Rule == "" {
		p.Rule = station.Visual
	}
	to := e.ChargeAt(p, o.Pos, o.AltFt)
	p.Phase, p.Want = model.PhEnroute, &nlu.Parsed{Intent: "regime", Score: 1, Request: true, Norm: strings.ToLower(p.Reg)}
	if to.Zone.Old {
		p.Phase = model.PhLeft
		e.Say(p, "", "", "resume own navigation, frequency change approved, good day")
		return
	}
	e.Pass(p, to)
	e.Say(p, "contact", "", "%s, good day", e.Contact(p, to.Zone.Station(to.Svc), e.ZoneFreqs(to.Zone, to.Svc)))
}

// watchInbound guides an arrival, even if the pilot forgets to report the entry point.
func (e *Engine) watchInbound(s *sighting) {
	p, o := s.p, s.o
	if p.Pad {
		return
	}
	if p.Vector && s.quiet {
		e.Vectors.Vector(p, o, "")
		return
	}
	if pt := e.F.Point(p.Via); pt != nil && (o.Pos.Sub(pt.Pos).Len() < config.Circuit.ViaReached || s.away < pt.Pos.Sub(e.F.Center()).Len()-config.Circuit.ViaPassed) {
		// Point passed without a report: ATC carries on by itself.
		if p.ViaAt.IsZero() {
			p.ViaAt = s.now
		} else if s.quiet && s.now.Sub(p.ViaAt) > config.Circuit.ViaEvery {
			e.Vectors.Inbound(p, nlu.Parsed{Point: pt.Key})
			return
		}
	}
	e.Vectors.AutoFinal(p, o, s.quiet)
}

// watchPattern ends an extended downwind when the traffic ahead has gone.
func (e *Engine) watchPattern(s *sighting) {
	p, o := s.p, s.o
	if p.Extend {
		if l, _ := o.Leg(e.F, p.Rwy); l == "final" || l == "base" {
			p.Extend = false
		} else if e.Squeeze(p, o) == nil && s.quiet {
			p.Extend = false
			e.Say(p, "join", p.Rwy, "turn base now, runway %s, report final", p.Rwy)
		}
	}
	e.Vectors.AutoFinal(p, o, s.quiet)
}

// unsafeFinal orders a go-around on short final when the runway or the spacing requires
// it. True if it did.
func (e *Engine) unsafeFinal(s *sighting) bool {
	p, o := s.p, s.o
	l, d := o.Leg(e.F, p.Rwy)
	if o.Ground || l != "final" || d >= config.Runway.LastCall || o.Agl(e.F) >= config.Runway.LastCallUnder || p.Touched {
		return false
	}
	if t := e.RunwayBusy(p); t != nil && t.GS < 40 || t != nil && d < config.Runway.LastBusy {
		e.Runway.GoAround(p, "")
		return true
	}
	if n, _, gap := e.Sequence(p, p.Rwy, d); n > 1 && gap > 0 && gap < config.Spacing.Squeezed {
		e.Runway.GoAround(p, "too close to preceding traffic, ")
		return true
	}
	return false
}

// touchdown notes the wheels on the runway. True if the landing roll ends.
func (e *Engine) touchdown(s *sighting) bool {
	p, o := s.p, s.o
	if !s.onRwy {
		return false
	}
	p.Touched = true
	if o.GS > 0 && (p.Kind == "stop" && o.GS < config.Runway.RollEnd || o.GS < config.Runway.Stopping) { // so slow, a touch-and-go is a full stop
		e.leaveRunway(p)
		return true
	}
	return false
}

// leaveRunway gives the exit at the end of the landing roll, then the ground frequency.
func (e *Engine) leaveRunway(p *model.Pilot) {
	if p.Rwy == "" {
		p.Rwy, _ = e.Runways()
	}
	p.Phase, p.Landed, p.Kind, p.Circuits, p.Pending = model.PhRollout, true, "stop", false, ""
	p.StopIFR(false)
	e.Say(p, "taxi", "", "%s, %s", e.Runway.Vacate(p.Rwy), e.Runway.WhenVacated(p))
}

// watchClimbOut: go-around, touch-and-go or low pass finished.
func (e *Engine) watchClimbOut(s *sighting) {
	p, o := s.p, s.o
	dd, _ := e.F.Rel(p.Rwy, o.Pos)
	if !o.Ground && -dd > 600 && o.VS > 200 && (p.Touched || -dd > e.F.Length*0.6) && math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) < 60 && o.Agl(e.F) > 150 {
		if p.IFR.App != "" {
			e.Instruments.Missed(p, "")
			return
		}
		p.Phase, p.Touched, p.Pending = model.PhPattern, false, ""
		e.Say(p, "join", p.Rwy, "%s-hand circuit runway %s, report downwind", geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
	}
}
