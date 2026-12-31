package atc

import (
	"math"
	"strings"
	"time"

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
	if len(e.Zones.NoFly) > 0 {
		p := e.Pilots["own"]
		e.Zones.ZoneWatch(e.Tr.Own, p == nil || now.Sub(p.LastAt) > 5*time.Second)
	}
	for _, p := range e.Pilots {
		if !p.Contacted || p.Phase == model.PhLeft {
			continue
		}
		o := e.Track(p)
		quiet := now.Sub(p.LastAt) > 5*time.Second // let the pilot answer
		if p.Pending == "takeoff" && quiet {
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
		if o == nil {
			if p.Pending == "landing" && quiet && e.RunwayBusy(p) == nil {
				e.Runway.Landing(p, true)
			}
			continue
		}
		if e.nordoTick(p, o) {
			continue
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
		if !o.Ground && o.Agl(e.F) > 300 && p.Rule != "T" && (p.Phase == model.PhEnroute || o.Pos.Sub(e.F.Center()).Len() < 20*geo.Nm) {
			e.Conflicts(p, o)
		}
	}
}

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
	if e.Instruments.IfrWatch(p, o, quiet) {
		return
	}
	radar := p.IFR.App == model.AppRadar
	if !radar && p.Svc != "" && p.Svc != station.Tower && (p.Phase == model.PhPattern || p.Phase == model.PhCleared || p.Phase == model.PhLineup) || p.Svc == station.Ground && !o.Ground {
		// The pilot has not switched to tower: remind them without clearing anything.
		if quiet && e.Once(p, "handoff", time.Minute) {
			e.Wrong(p, station.Tower)
		}
		return
	}
	if (p.Phase == model.PhPattern || p.Phase == model.PhCleared) && e.Strips.WrongStrip(p, o, quiet) {
		return
	}
	e.Ground.Crossing(p, o)
	onRwy := o.OnRunway(e.F)
	away := o.Pos.Sub(e.F.Center()).Len()
	switch p.Phase {
	case model.PhTaxi, model.PhHold:
		e.Ground.Strayed(p, o)
		if !o.Ground {
			p.Phase, p.Pending = model.PhDep, ""
			return
		}
		if onRwy && o.GS > 2 && e.Once(p, "incursion", 90*time.Second) {
			p.Phase = model.PhLineup
			if why, _ := e.Runway.TakeoffBlock(p, p.Rwy); why != "" {
				e.Say(p, "", "", "you have entered the runway without clearance, vacate immediately, traffic %s", why)
				p.Phase = model.PhHold
			} else {
				e.Say(p, "hold", p.Rwy, "you have entered the runway without clearance, hold position, report ready for departure")
			}
		}
	case model.PhLineup:
		if o.GS > 45 && e.Once(p, "roll", time.Minute) {
			if why, _ := e.Runway.TakeoffBlock(p, p.Rwy); why != "" {
				e.Say(p, "", "", "stop immediately, you are not cleared for takeoff, traffic %s", why)
			} else {
				p.Phase, p.Pending = model.PhTakeoff, ""
				e.Say(p, "", "", "no takeoff clearance was issued, runway is clear, continue")
			}
		}
	case model.PhTakeoff:
		if !o.Ground && o.Agl(e.F) > 150 {
			p.Phase, p.Touched = model.PhDep, false
			if p.Circuits {
				p.Phase = model.PhPattern
			}
		}
	case model.PhDep:
		if p.IFR.On && p.Svc == station.Tower && away > 3*geo.Nm && quiet {
			if e.Once(p, "handoff", time.Minute) {
				e.Say(p, "contact", "", "%s", e.Handoff(p, station.Approach, ""))
			}
			return
		}
		if d := p.IFR.Dest; p.Reg != "" && p.Svc != "" && away > 15*geo.Nm && quiet || p.IFR.On && d != nil && d != e.F.Main() && p.Svc != "" && away > 15*geo.Nm && quiet && e.Regimes.ToField(d).Sub(o.Pos).Len() > 40*geo.Nm {
			// Far from any airfield: the en-route unit for the flight rules takes over.
			if p.Reg == "" {
				p.Reg = station.CAG
			}
			if p.Rule == "" {
				p.Rule = "V"
			}
			svc := station.OfRegime(p.Reg)
			p.Phase, p.Want = model.PhEnroute, &nlu.Parsed{Intent: "regime", Score: 1, Request: true, Norm: strings.ToLower(p.Reg)}
			p.Zone = geo.ZoneOf[e.F]
			if p.Zone.Old {
				p.Phase = model.PhLeft
				e.Say(p, "", "", "resume own navigation, frequency change approved, good day")
				return
			}
			e.Transfer(p, svc)
			e.Say(p, "contact", "", "%s, good day", e.Contact(p, p.Zone.Station(svc), e.ZoneFreqs(p.Zone, svc)))
			return
		}
		if d := p.IFR.Dest; p.IFR.On && d != nil && away > 15*geo.Nm && quiet {
			p.Phase = model.PhLeft
			if d == e.F.Main() {
				p.Phase = model.PhInbound
				return
			}
			e.Say(p, "contact", "", "%s, good day", e.Contact(p, d.Name+" Approach", d.Freqs(station.Approach)))
			return
		}
		if p.Reg != "" && p.Svc != "" {
			return
		}
		if away > 10*geo.Nm && quiet {
			p.Phase = model.PhLeft
			e.Say(p, "", "", "leaving %s control zone, resume own navigation, frequency change approved, good day", e.F.Name)
		}
	case model.PhInbound:
		if p.Pad {
			return
		}
		if p.Vector && quiet {
			e.Vectors.Vector(p, o, "")
			return
		}
		if pt := e.F.Point(p.Via); pt != nil && (o.Pos.Sub(pt.Pos).Len() < 0.8*geo.Nm || away < pt.Pos.Sub(e.F.Center()).Len()-0.5*geo.Nm) {
			// Point passed without a report: ATC carries on by itself.
			if p.ViaAt.IsZero() {
				p.ViaAt = now
			} else if quiet && now.Sub(p.ViaAt) > 12*time.Second {
				e.Vectors.Inbound(p, nlu.Parsed{Point: pt.Key})
				return
			}
		}
		e.Vectors.AutoFinal(p, o, quiet)
	case model.PhPattern:
		if p.Extend {
			if l, _ := o.Leg(e.F, p.Rwy); l == "final" || l == "base" {
				p.Extend = false
			} else if e.Squeeze(p, o) == nil && quiet {
				p.Extend = false
				e.Say(p, "join", p.Rwy, "turn base now, runway %s, report final", p.Rwy)
			}
		}
		e.Vectors.AutoFinal(p, o, quiet)
	case model.PhCleared:
		l, d := o.Leg(e.F, p.Rwy)
		if !o.Ground && l == "final" && d < 1.3*geo.Nm && o.Agl(e.F) < 900 && !p.Touched {
			if t := e.RunwayBusy(p); t != nil && t.GS < 40 || t != nil && d < 0.5*geo.Nm {
				e.Runway.GoAround(p, "")
				return
			}
			if n, _, gap := e.Sequence(p, p.Rwy, d); n > 1 && gap > 0 && gap < 0.5*geo.Nm {
				e.Runway.GoAround(p, "too close to preceding traffic, ")
				return
			}
		}
		if onRwy {
			p.Touched = true
			if p.Kind == "stop" && o.GS < 60 && o.GS > 0 {
				p.Phase, p.Landed = model.PhRollout, true
				p.StopIFR(false)
				e.Say(p, "taxi", "", "%s, %s", e.Runway.Vacate(p.Rwy), e.Runway.WhenVacated(p))
				return
			}
		}
		dd, _ := e.F.Rel(p.Rwy, o.Pos)
		if !o.Ground && -dd > 600 && o.VS > 200 && (p.Touched || -dd > e.F.Length*0.6) && math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) < 60 && o.Agl(e.F) > 150 {
			// Go-around, touch-and-go or low pass finished.
			if p.IFR.App != "" {
				e.Instruments.Missed(p, "")
				return
			}
			p.Phase, p.Touched, p.Pending = model.PhPattern, false, ""
			e.Say(p, "join", p.Rwy, "%s-hand circuit runway %s, report downwind", geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
		}
	}
}
