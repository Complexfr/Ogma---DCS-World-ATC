package atc

import (
	"fmt"
	"math"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// ---- Departure and transit -----------------------------------------------------

func (e *Engine) airborne(r *request) {
	p, o := r.p, r.o
	if r.ground {
		e.Say(p, "", "", "you appear to be on the ground")
		return
	}
	p.Phase = model.PhDep
	if p.IFR.On && o != nil {
		if p.Svc == station.Tower {
			e.Say(p, "contact", "", "%s", e.Handoff(p, station.Approach, ""))
		} else {
			e.Instruments.IfrDepart(p, o)
		}
		return
	}
	if p.Circuits {
		p.Phase = model.PhPattern
		e.Say(p, "join", p.Rwy, "roger, %s-hand circuit runway %s, report downwind", geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
	} else {
		e.Say(p, "", "", "roger, resume own navigation, report leaving the frequency")
	}
}

func (e *Engine) unrestrictedClimb(r *request) {
	p := r.p
	if r.ground {
		if p.Phase == model.PhLineup || reNowReady.MatchString(r.q.Norm) && p.Phase != model.PhTakeoff { // "ready, request unrestricted climb"
			p.Pre += "unrestricted climb approved, "
			e.Ground.WantTakeoff(p, r.q)
			p.Pre = ""
			return
		}
		e.Say(p, "", "", "unrestricted climb approved after departure")
		return
	}
	p.Phase = model.PhDep
	e.Say(p, "", "", "unrestricted climb approved, remain V F R, report leaving the frequency%s", e.TrafficTail(p))
}

// transit answers a request to cross the control zone.
func (e *Engine) transit(r *request) {
	if r.ground {
		e.Say(r.p, "hold", "", "hold position, say your intentions")
		return
	}
	r.p.Phase = model.PhDep
	e.Say(r.p, "", "", "transit approved, %d feet or below, %sreport leaving the control zone%s", e.F.MaxFt, e.QnhText(), e.TrafficTail(r.p))
}

// position answers a position report, depending on what the pilot is doing.
func (e *Engine) position(r *request) {
	p, o := r.p, r.o
	out := p.Phase == model.PhDep || p.Phase == model.PhTakeoff
	pt := e.F.Point(r.q.Point)
	switch {
	case pt != nil && (out || p.Phase == model.PhLeft):
		if o != nil && o.Pos.Sub(pt.Pos).Len() > config.Circuit.AtPoint {
			e.Say(p, "", "", "roger, %s", e.ToPoint(o, pt))
		} else {
			p.Exit = ""
			e.Say(p, "", "", "roger, resume own navigation, report leaving the frequency")
		}
	case out:
		e.Say(p, "", "", "roger")
	case p.Phase == model.PhPattern || p.Phase == model.PhCleared:
		e.Say(p, "", "", "roger, continue")
	case r.q.Point == "" && p.Via != "":
		e.Say(p, "join", p.Rwy, "roger, report point %s", e.F.Point(p.Via).Name)
	default:
		e.Vectors.Inbound(p, r.q)
	}
}

// leave lets the pilot change frequency.
func (e *Engine) leave(r *request) {
	p := r.p
	if p.Phase == model.PhLeft && !r.q.Request { // final goodbye: no reply
		p.Pre = ""
		return
	}
	if r.ground {
		e.Say(p, "", "", "frequency change approved, good day")
		return
	}
	p.Phase, p.Pending, p.Vector = model.PhLeft, "", false
	sq := ""
	if p.Code != "" && !p.CodeV { // end of radar service: common code
		sq = e.Regimes.SquawkVFR(p)
	}
	e.Say(p, "", "", "frequency change approved, %sresume own navigation, good day", sq)
}

func (e *Engine) trafficService(r *request) {
	if r.o == nil {
		e.Say(r.p, "", "", "unable, no radar contact")
		return
	}
	e.Say(r.p, "", "", "identified, traffic service, %sreport leaving the frequency%s", e.QnhText(), e.TrafficTail(r.p))
}

func (e *Engine) orbit(r *request) {
	if r.ground {
		e.Say(r.p, "", "", "you appear to be on the ground")
		return
	}
	side := reSide.FindString(r.q.Norm) // the side the pilot asks for, or that of the circuit
	if side == "" {
		side = geo.SideWord(e.F.PatternSide(e.Dep(r.p)))
	}
	e.Say(r.p, "", "", "orbit %s approved, report complete", side)
}

// ---- Arrival and circuit -------------------------------------------------------

func (e *Engine) overhead(r *request) {
	r.p.Overhead = true
	e.Vectors.Inbound(r.p, r.q)
}

func (e *Engine) simulatedFlameout(r *request) {
	p := r.p
	if r.ground {
		e.Say(p, "", "", "you appear to be on the ground")
		return
	}
	e.SetArr(p, r.q)
	p.Phase, p.Overhead, p.Kind = model.PhInbound, true, "low"
	e.Say(p, "join", p.Rwy, "simulated flameout approved runway %s, %s%sreport high key", p.Rwy, e.WindText(), e.QnhText())
}

func (e *Engine) highKey(r *request) {
	p := r.p
	e.SetArr(p, r.q)
	p.Phase = model.PhPattern
	e.Say(p, "join", p.Rwy, "roger, runway %s, report low key", p.Rwy)
}

func (e *Engine) lowKey(r *request) {
	e.SetArr(r.p, r.q)
	r.p.Overhead = false
	e.Runway.Landing(r.p, false)
}

// initial answers "initial": the break is approved, with the place in the sequence. Far from the
// airfield, or on request, it is still to come.
func (e *Engine) initial(r *request) {
	p := r.p
	if r.ground {
		e.Say(p, "", "", "you appear to be on the ground")
		return
	}
	e.SetArr(p, r.q)
	if r.q.Request || !p.Overhead && r.o != nil && r.o.Pos.Sub(e.F.Center()).Len() > config.Circuit.InitialFar {
		p.Overhead, p.Phase, p.Via = true, model.PhInbound, ""
		e.Say(p, "join", p.Rwy, "overhead approach approved runway %s, %d feet, report 5 mile initial", p.Rwy, e.F.CircuitFt)
		return
	}
	p.Overhead, p.Phase = true, model.PhPattern
	seq := "number 1"
	if n, a, _ := e.Sequence(p, p.Rwy, 1e9); a != nil {
		seq = e.FollowText(n, a, p.Rwy)
	}
	e.Say(p, "join", p.Rwy, "%s, %s break approved runway %s%s, report base", seq, geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy, e.FlightTail(p, "break"))
}

func (e *Engine) overheadBreak(r *request) {
	if e.breaksToCircle(r) {
		return
	}
	e.SetArr(r.p, r.q)
	r.p.Phase = model.PhPattern
	e.Say(r.p, "", "", "roger, report base, check gear down")
}

// circuitLeg answers a report on downwind, base or final.
func (e *Engine) circuitLeg(r *request) {
	p, o := r.p, r.o
	if r.q.Intent != "final" && e.breaksToCircle(r) {
		return
	}
	if p.Pad && r.air {
		e.Vectors.PadLand(p)
		return
	}
	if r.ground {
		e.Say(p, "", "", "you appear to be on the ground")
		return
	}
	if o != nil && r.q.Intent == "final" && (p.IFR.Fix || p.IFR.Talk) {
		if p.IFR.App == model.AppILS {
			e.Instruments.Established(p, o, true)
		}
		return
	}
	e.Vectors.LegReport(p, r.q)
}

func (e *Engine) wantLanding(r *request) {
	p, o := r.p, r.o
	if r.ground && p.Phase != model.PhCleared {
		e.Say(p, "", "", "you appear to be on the ground, say your request")
		return
	}
	if p.Pad && r.air {
		e.Vectors.PadLand(p)
		return
	}
	switch {
	case p.Phase == model.PhCleared && !r.q.Request && !r.newKind:
	case p.Phase == model.PhPattern || p.Phase == model.PhCleared:
		e.Runway.Landing(p, false)
	default:
		if o != nil {
			arr, _ := e.Runways()
			if l, d := o.Leg(e.F, arr); l == "final" && d < config.Circuit.FinalCalled {
				e.SetArr(p, r.q)
				p.Phase = model.PhPattern
				e.Runway.Landing(p, false)
				return
			}
		}
		e.Vectors.Inbound(p, r.q)
	}
}

func (e *Engine) goAround(r *request) {
	if r.p.IFR.App != "" && r.air {
		e.Instruments.Missed(r.p, "roger, ")
		return
	}
	e.Runway.GoAround(r.p, "roger, ")
}

func (e *Engine) abortApproach(r *request) {
	p := r.p
	p.StopIFR(true)
	p.Vector, p.Pending, p.Extend, p.CircleTo = false, "", false, ""
	p.Phase, p.Via, p.Overhead, p.From = model.PhInbound, "", false, ""
	e.Say(p, "", "", "roger, approach cancelled, say your intentions")
}

func (e *Engine) cancelIFR(r *request) {
	r.p.StopIFR(false)
	r.p.Vector = false
	if r.ground {
		e.Say(r.p, "", "", "I F R clearance cancelled, say your intentions")
		return
	}
	e.Say(r.p, "", "", "I F R cancelled, remain V F R, say your intentions")
}

// ---- Emergencies ---------------------------------------------------------------

func (e *Engine) mayday(r *request) {
	p, o := r.p, r.o
	arr, _ := e.Runways()
	if o != nil {
		// Most direct runway: the emergency comes before the wind.
		if d, c := e.F.Rel(e.F.Other(arr), o.Pos); d > 0 && math.Abs(c) < d {
			arr = e.F.Other(arr)
		}
	}
	if r.ground {
		e.Say(p, "", "", "roger mayday, emergency services on the way, hold position and report souls on board")
		return
	}
	p.Rwy, p.Phase, p.Pending, p.Kind, p.Vector = arr, model.PhCleared, "", "stop", false
	dir := ""
	if o != nil {
		v := e.F.Center().Sub(o.Pos)
		dir = fmt.Sprintf("field heading %s, %s, ", e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	}
	e.Say(p, "land", "", "roger mayday, %srunway %s, %scleared to land, emergency services standing by%s", dir, arr, e.WindText(), map[bool]string{false: ", squawk 7700"}[e.Transponder.NoXP(p)])
}

func (e *Engine) panPan(r *request) {
	p := r.p
	p.Kind, p.Overhead = "stop", false
	if r.ground {
		e.Say(p, "", "", "roger, say your intentions")
		return
	}
	e.SetArr(p, r.q)
	p.Phase = model.PhPattern
	e.Say(p, "join", p.Rwy, "roger, priority landing, straight-in approach runway %s, %sreport final", p.Rwy, e.WindText())
}
