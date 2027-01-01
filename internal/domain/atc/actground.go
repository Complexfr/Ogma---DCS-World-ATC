package atc

import (
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/station"
)

// ---- Requests made on the ground -----------------------------------------------

func (e *Engine) startUp(r *request) {
	p := r.p
	e.PickDep(p, r.q)
	e.Plans.PlanGreet(p)
	p.Phase = model.PhStart
	e.Say(p, "startup", p.Rwy, "start-up approved, runway in use %s, %s%s%sreport ready to taxi", p.Rwy, e.WindText(), e.QnhText(), e.Slotter.DepSlot(p, config.Slots.AskStartup))
}

func (e *Engine) taxi(r *request) {
	if r.air {
		e.Say(r.p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	if r.p.Phase == model.PhRollout {
		e.Vectors.TaxiBack(r.p)
		return
	}
	e.Ground.Taxi(r.p, r.q)
}

func (e *Engine) notReady(r *request) {
	p := r.p
	if p.Pending == "takeoff" || p.Phase == model.PhLineup || p.Phase == model.PhHold {
		p.Pending = ""
		e.Say(p, "hold", "", "roger, hold position, report ready")
	} else {
		e.Say(p, "", "", "roger, standing by")
	}
}

func (e *Engine) takeoff(r *request) {
	if r.ground && e.Ground.StillCrossing(r.p) {
		return
	}
	e.Ground.WantTakeoff(r.p, r.q)
}

func (e *Engine) cancelTakeoff(r *request) {
	p := r.p
	p.Pending = ""
	if r.air {
		e.Say(p, "", "", "roger, say your intentions")
		return
	}
	p.Phase = model.PhHold
	if r.o != nil && r.o.OnRunway(e.F) {
		e.Say(p, "", "", "roger, takeoff cancelled, vacate the runway when able and report vacated")
		p.Phase = model.PhRollout
	} else {
		e.Say(p, "hold", e.Dep(p), "roger, takeoff cancelled, hold short runway %s", e.Dep(p))
	}
}

func (e *Engine) shutdown(r *request) {
	if !r.ground {
		e.Say(r.p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	r.p.Phase, r.p.Pending = model.PhNew, ""
	e.Say(r.p, "", "", "roger, shutdown approved, good day")
}

// crossRunway answers a request to cross a runway while taxiing.
func (e *Engine) crossRunway(r *request) {
	p := r.p
	if r.air {
		e.Vectors.Inbound(p, r.q)
		return
	}
	rw := r.q.Runway
	if e.Ground.AskCross(p, rw, r.q.Request) {
		return
	}
	if rw == "" {
		rw = e.Dep(p)
	}
	if t := e.RunwayBusy(p); t != nil {
		e.Say(p, "hold", rw, "hold short runway %s, %s on the runway", rw, t.Kind().Spoken)
		return
	}
	for _, end := range []string{e.F.RwyA, e.F.RwyB} {
		for _, t := range e.Others(p) {
			if l, d := t.Leg(e.F, end); l == "final" && d < config.Runway.KeepClear {
				e.Say(p, "hold", rw, "hold short runway %s, traffic %s", rw, model.FinalText(t, d))
				return
			}
		}
	}
	e.Say(p, "hold", rw, "cross runway %s, report vacated", rw)
}

// slowed answers "speed under control" after a landing: the pilot is ready for the exit.
func (e *Engine) slowed(r *request) {
	switch {
	case r.air:
		e.Say(r.p, "", "", "roger")
	case r.o != nil && r.o.OnRunway(e.F) || r.o == nil && r.p.Phase == model.PhCleared:
		e.leaveRunway(r.p)
	default:
		e.Vectors.TaxiBack(r.p)
	}
}

func (e *Engine) vacated(r *request) {
	if r.o != nil && r.o.OnRunway(e.F) {
		if r.q.Request { // "request vacate the runway"
			e.leaveRunway(r.p)
			return
		}
		e.Say(r.p, "", "", "you appear to be still on the runway, report when vacated")
		return
	}
	e.Vectors.TaxiBack(r.p)
}

// circuits answers a request for touch-and-goes, from the ground or in flight.
func (e *Engine) circuits(r *request) {
	p, o := r.p, r.o
	p.Circuits, p.Kind = true, "tg"
	if r.ground && p.Phase == model.PhTakeoff { // already cleared for takeoff
		e.Say(p, "", "", "closed traffic approved, report downwind")
		return
	}
	if r.ground && p.Rwy != "" && (o.OnRunway(e.F) || o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() < config.Taxi.AtHold) && r.q.Runway == "" {
		p.Phase = model.PhHold // already at the holding point: do not make them taxi again
		e.Say(p, "", "", "closed traffic approved, %s", e.ReadyCall(p))
		return
	}
	if !r.ground && (o != nil || p.Phase != model.PhNew && p.Phase != model.PhStart && p.Phase != model.PhTaxi) {
		e.Vectors.Inbound(p, r.q)
		return
	}
	if p.Phase == model.PhTaxi || p.Phase == model.PhHold {
		e.PickDep(p, r.q)
		e.Say(p, "taxi", p.Rwy, "circuits approved, taxi to %s, %s%s", e.Ground.TaxiRoute(p), e.Transponder.GroundCode(p), e.Handoff(p, station.Tower, e.ReadyCall(p))+e.Runway.WhenReady(p))
	} else {
		e.Ground.Taxi(p, r.q)
	}
}
