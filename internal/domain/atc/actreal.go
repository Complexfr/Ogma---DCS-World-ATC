package atc

import (
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/phrase"
)

// ---- Everyday reports and questions ----------------------------------------------

// levelReport answers "passing 2000 for 6000": a first call, or a plain acknowledgement.
func (e *Engine) levelReport(r *request) {
	p := r.p
	switch {
	case r.air && (p.Phase == model.PhTakeoff || p.Phase == model.PhDep):
		e.airborne(r)
	case r.air && p.Last == "":
		e.greet(r)
	default:
		e.Say(p, "", "", "roger")
	}
}

// souls answers the number on board and the fuel remaining.
func (e *Engine) souls(r *request) {
	e.Say(r.p, "", "", "roger, emergency services informed")
}

// assistance sends the fire trucks or the medical services.
func (e *Engine) assistance(r *request) {
	p := r.p
	switch {
	case r.ground:
		e.Say(p, "", "", "roger, emergency services on the way, hold position")
	case p.Phase == model.PhCleared || p.Phase == model.PhPattern:
		e.Say(p, "", "", "roger, emergency services will meet you on the runway")
	default:
		e.Say(p, "", "", "roger, emergency services will meet you on the runway, do you declare an emergency")
	}
}

// landingCheck answers "are we cleared to land?", which is a question and not a readback.
func (e *Engine) landingCheck(r *request) {
	p := r.p
	if r.air && p.Phase == model.PhCleared {
		e.Say(p, "land", p.Rwy, "affirm, runway %s, %s%s", p.Rwy, e.WindText(), e.ClearText(p))
		return
	}
	if r.air && p.Phase != model.PhPattern {
		p.Pre += "negative, "
	}
	e.wantLanding(r)
}

// otherField gives the way to another airfield that the pilot names.
func (e *Engine) otherField(r *request) bool {
	f := model.DestOf(r.q.Norm, e.F)
	if f == nil || r.o == nil || r.ground {
		return false
	}
	v := e.F.Local(f.Geo(f.Center())).Sub(r.o.Pos)
	e.Say(r.p, "", "", "%s airfield heading %s, %s", f.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	return true
}

// instruments starts an instrument approach. "ILS runway 13" said during that approach is a
// report, usually the first call to the tower: it must not start the vectors again.
func (e *Engine) instruments(r *request) {
	if r.air && !r.q.Request && r.p.IFR.App != "" && (r.q.Runway == "" || r.q.Runway == r.p.Rwy) {
		e.Say(r.p, "join", r.p.Rwy, "continue approach runway %s", r.p.Rwy)
		return
	}
	e.Instruments.WantIFR(r.p, r.q)
}
