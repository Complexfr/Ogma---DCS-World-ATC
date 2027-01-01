package atc

import (
	"fmt"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// ---- Information given to the pilot --------------------------------------------

// greet answers a first call without a request.
func (e *Engine) greet(r *request) {
	p, o := r.p, r.o
	if p.Phase == model.PhRollout && o != nil && o.OnRunway(e.F) {
		e.Say(p, "", "", "report runway vacated") // called too early, still on the runway
		return
	}
	if r.air && p.IFR.On && (p.Phase == model.PhTakeoff || p.Phase == model.PhDep) {
		e.Instruments.IfrDepart(p, o)
		return
	}
	if r.air && p.IFR.On && p.IFR.Dest == e.F.Main() && p.IFR.App == "" {
		e.Instruments.WantIFR(p, nlu.Parsed{Intent: "ifr"})
		return
	}
	if !p.Greeted && e.Persona(p).Hello != "" {
		e.Say(p, "", "", "pass your message") // already greeted
		return
	}
	e.Say(p, "", "", "good day, pass your message")
}

func (e *Engine) sayAgain(r *request) {
	p := r.p
	if p.Last == "" {
		e.Say(p, "", "", "pass your message")
	} else {
		e.Say(p, p.LastKind, p.LastRwy, "I say again, %s", model.StripAgain(p.Last))
	}
}

// tellAltitudes gives the ceiling of a point, or those of the control zone and circuit.
func (e *Engine) tellAltitudes(r *request) {
	if pt := e.F.Point(r.q.Point); pt != nil {
		e.Say(r.p, "", "", "point %s, %d feet or below", pt.Name, e.F.MaxFt)
		return
	}
	e.Say(r.p, "", "", "control zone %d feet or below, %s", e.F.MaxFt, e.circuitHeight())
}

func (e *Engine) circuitHeight() string {
	return fmt.Sprintf("circuit altitude %d feet", e.F.CircuitFt)
}

func (e *Engine) tellWind(r *request) {
	if w := e.WindText(); w != "" {
		e.Say(r.p, "", "", "%s", model.Trim(w))
	} else {
		e.Say(r.p, "", "", "wind information not available")
	}
}

func (e *Engine) tellPressure(r *request) {
	if e.QNH > 0 && strings.Contains(r.q.Norm, "qfe") { // pressure at airfield level
		e.Say(r.p, "", "", "%s", e.Press("QFE", "QFE", e.QNH-e.F.ElevFt/geo.FtHpa))
	} else if w := e.QnhText(); w != "" {
		e.Say(r.p, "", "", "%s", model.Trim(w))
	} else {
		e.Say(r.p, "", "", "pressure information not available")
	}
}

// tellInformation sums up the ATIS.
func (e *Engine) tellInformation(r *request) {
	arr, dep := e.Runways()
	rwy := "runway in use " + arr
	if arr != dep {
		rwy = "landing runway " + arr + ", departure runway " + dep
	}
	name, _ := e.CurrentAtis()
	e.Say(r.p, "", "", "%s", model.Trim("information "+name+", "+rwy+", "+e.WindText()+e.WxText()+e.QnhText()))
}

var reFieldSight = phrase.RegexpMust(`\b(field|airfield|airport|runway)( is)? (now )?in sight\b|\b(field|airfield|airport|runway) visual\b`)

func (e *Engine) trafficInSight(r *request) {
	if r.p.Adv != "" {
		r.p.Visual[r.p.Adv] = e.Now()
	}
	if reFieldSight.MatchString(r.q.Norm) { // the field, not an aircraft
		e.Say(r.p, "", "", "roger")
		return
	}
	e.Say(r.p, "", "", "roger, maintain visual separation")
}

func (e *Engine) trafficNotSeen(r *request) {
	p := r.p
	t := e.Tr.Others[p.Adv]
	if t == nil || r.o == nil {
		e.Say(p, "", "", "roger")
		return
	}
	delete(p.Visual, p.Adv)
	e.Say(p, "", "", "roger, %s", e.TrafficText(r.o, t))
}

// tellHeading gives the way to a point or to the field, or guides on the ground.
func (e *Engine) tellHeading(r *request) {
	p, o := r.p, r.o
	if r.ground && (p.Phase == model.PhTaxi || p.Phase == model.PhHold || p.Phase == model.PhRollout) {
		e.Ground.Direct(p)
		return
	}
	if o == nil {
		e.Say(p, "", "", "I do not have your position, proceed visually")
		return
	}
	if pt := e.F.Point(r.q.Point); pt != nil {
		e.Say(p, "vector", "", "%s", e.ToPoint(o, pt))
		return
	}
	if e.otherField(r) {
		return
	}
	v := e.F.Center().Sub(o.Pos)
	if v.Len() < config.Circuit.Overhead {
		e.Say(p, "", "", "the field is at your %s, %s", phrase.Clock(v.Hdg(), o.Trk), phrase.Miles(v.Len()))
		return
	}
	e.Say(p, "vector", "", "%s airfield heading %s, %s", e.F.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
}
