package atc

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

func (e *Engine) act(p *model.Pilot, q nlu.Parsed) {
	e.MarkDid(q.Intent)
	o := e.Track(p)
	ground := o != nil && o.Ground
	air := o != nil && !o.Ground
	if ground && e.F.Point(q.Point) != nil {
		p.Exit = q.Point
	}
	if q.Kind != "" && q.Intent != "takeoff" {
		p.Kind = q.Kind
	}
	// On the ground, "when airborne, request to re-enter the pattern" asks for traffic patterns.
	if ground && nlu.ReRePattern.MatchString(q.Norm) && (q.Intent == "inbound" || q.Intent == "airborne") {
		q.Intent = "circuits"
	}
	if q.Intent == "mayday" || q.Intent == "pan" || q.Intent == "minfuel" {
		e.Surprises.Urgent(p)
	}
	if e.Strips.Closed(p, q, o) || e.Vectors.Local(p, q, o) || e.plainTalk(p, q, o) {
		return
	}
	if e.procs(p, q, o) {
		return
	}
	switch q.Intent {
	case "flightplan":
		e.Plans.PlanAsk(p, q)
	case "transq":
		e.SaysTL(p)
	case "slotq":
		e.Slotter.SlotAsk(p, q)
	case "freqq":
		e.FreqAsk(p, q)
	case "radiocheck":
		e.Say(p, "", "", "%s", e.Readability(p))
	case "hello":
		if p.Phase == model.PhRollout && o != nil && o.OnRunway(e.F) {
			e.Say(p, "", "", "report runway vacated") // called too early, still on the runway
			return
		}
		if air && p.IFR.On && (p.Phase == model.PhTakeoff || p.Phase == model.PhDep) {
			e.Instruments.IfrDepart(p, o)
			return
		}
		if air && p.IFR.On && p.IFR.Dest == e.F.Main() && p.IFR.App == "" {
			e.Instruments.WantIFR(p, nlu.Parsed{Intent: "ifr"})
			return
		}
		if !p.Greeted && e.Persona(p).Hello != "" {
			e.Say(p, "", "", "pass your message") // already greeted
			return
		}
		e.Say(p, "", "", "good day, pass your message")
	case "sayagain":
		if p.Last == "" {
			e.Say(p, "", "", "pass your message")
		} else {
			e.Say(p, p.LastKind, p.LastRwy, "I say again, %s", model.StripAgain(p.Last))
		}
	case "startup":
		e.PickDep(p, q)
		e.Plans.PlanGreet(p)
		p.Phase = model.PhStart
		e.Say(p, "startup", p.Rwy, "start-up approved, runway in use %s, %s%s%sreport ready to taxi", p.Rwy, e.WindText(), e.QnhText(), e.Slotter.DepSlot(p, 10*time.Minute))
	case "taxi":
		if air {
			e.Say(p, "", "", "you appear to be airborne, say your intentions")
			return
		}
		if p.Phase == model.PhRollout {
			e.Vectors.TaxiBack(p)
			return
		}
		e.Ground.Taxi(p, q)
	case "taxiback":
		e.Vectors.TaxiBack(p)
	case "notready", "standby":
		if p.Pending == "takeoff" || p.Phase == model.PhLineup || p.Phase == model.PhHold {
			p.Pending = ""
			e.Say(p, "hold", "", "roger, hold position, report ready")
		} else {
			e.Say(p, "", "", "roger, standing by")
		}
	case "lineup", "ready", "takeoff":
		if ground && e.Ground.StillCrossing(p) {
			return
		}
		e.Ground.WantTakeoff(p, q)
	case "cancel":
		p.Pending = ""
		if air {
			e.Say(p, "", "", "roger, say your intentions")
			return
		}
		p.Phase = model.PhHold
		if o != nil && o.OnRunway(e.F) {
			e.Say(p, "", "", "roger, takeoff cancelled, vacate the runway when able and report vacated")
			p.Phase = model.PhRollout
		} else {
			e.Say(p, "hold", e.Dep(p), "roger, takeoff cancelled, hold short runway %s", e.Dep(p))
		}
	case "airborne":
		if ground {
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
	case "altq":
		if pt := e.F.Point(q.Point); pt != nil {
			e.Say(p, "", "", "point %s, %d feet or below", pt.Name, e.F.MaxFt)
			return
		}
		e.Say(p, "", "", "control zone %d feet or below, circuit altitude %d feet", e.F.MaxFt, e.F.CircuitFt)
	case "shutdown":
		if !ground {
			e.Say(p, "", "", "you appear to be airborne, say your intentions")
			return
		}
		p.Phase, p.Pending = model.PhNew, ""
		e.Say(p, "", "", "roger, shutdown approved, good day")
	case "climb":
		if ground {
			if p.Phase == model.PhLineup || reNowReady.MatchString(q.Norm) && p.Phase != model.PhTakeoff { // "ready, request unrestricted climb"
				p.Pre += "unrestricted climb approved, "
				e.Ground.WantTakeoff(p, q)
				p.Pre = ""
				return
			}
			e.Say(p, "", "", "unrestricted climb approved after departure")
			return
		}
		p.Phase = model.PhDep
		e.Say(p, "", "", "unrestricted climb approved, remain V F R, report leaving the frequency%s", e.TrafficTail(p))
	case "circuits":
		p.Circuits, p.Kind = true, "tg"
		if ground && p.Phase == model.PhTakeoff { // already cleared for takeoff
			e.Say(p, "", "", "closed traffic approved, report downwind")
			return
		}
		if ground && p.Rwy != "" && (o.OnRunway(e.F) || o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() < 120) && q.Runway == "" {
			p.Phase = model.PhHold // already at the holding point: do not make them taxi again
			e.Say(p, "", "", "closed traffic approved, %s", e.ReadyCall(p))
			return
		}
		if ground || o == nil && (p.Phase == model.PhNew || p.Phase == model.PhStart || p.Phase == model.PhTaxi) {
			if p.Phase == model.PhTaxi || p.Phase == model.PhHold {
				e.PickDep(p, q)
				e.Say(p, "taxi", p.Rwy, "circuits approved, taxi to %s, %s%s", e.Ground.TaxiRoute(p), e.Transponder.GroundCode(p), e.Handoff(p, station.Tower, e.ReadyCall(p))+e.Runway.WhenReady(p))
			} else {
				e.Ground.Taxi(p, q)
			}
			return
		}
		e.Vectors.Inbound(p, q)
	case "inbound", "crossing", "position":
		if q.Intent == "crossing" {
			if air || o == nil {
				p.Phase = model.PhDep
				e.Say(p, "", "", "transit approved, %d feet or below, %sreport leaving the control zone%s", e.F.MaxFt, e.QnhText(), e.TrafficTail(p))
				return
			}
			e.Say(p, "hold", "", "hold position, say your intentions")
			return
		}
		if pt := e.F.Point(q.Point); pt != nil && q.Intent == "position" && (p.Phase == model.PhDep || p.Phase == model.PhTakeoff || p.Phase == model.PhLeft) {
			if o != nil && o.Pos.Sub(pt.Pos).Len() > 3*geo.Nm {
				e.Say(p, "", "", "roger, %s", e.ToPoint(o, pt))
			} else {
				p.Exit = ""
				e.Say(p, "", "", "roger, resume own navigation, report leaving the frequency")
			}
			return
		}
		if q.Intent == "position" && (p.Phase == model.PhDep || p.Phase == model.PhTakeoff) {
			e.Say(p, "", "", "roger")
			return
		}
		if q.Intent == "position" && (p.Phase == model.PhPattern || p.Phase == model.PhCleared) {
			e.Say(p, "", "", "roger, continue")
			return
		}
		if q.Point == "" && p.Via != "" && q.Intent == "position" {
			e.Say(p, "join", p.Rwy, "roger, report point %s", e.F.Point(p.Via).Name)
			return
		}
		e.Vectors.Inbound(p, q)
	case "overhead":
		p.Overhead = true
		e.Vectors.Inbound(p, q)
	case "vectors":
		e.Vectors.WantVectors(p, q)
	case "ifr":
		e.Instruments.WantIFR(p, q)
	case "cancelifr":
		p.StopIFR(false)
		p.Vector = false
		if ground {
			e.Say(p, "", "", "I F R clearance cancelled, say your intentions")
			return
		}
		e.Say(p, "", "", "I F R cancelled, remain V F R, say your intentions")
	case "regime":
		e.Regimes.Regime(p, q)
	case "opsdone":
		e.Say(p, "", "", "roger, say your intentions")
	case "level":
		e.Instruments.Level(p, q, o)
	case "holding":
		e.Instruments.Holding(p, q, o)
	case "orbit":
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return
		}
		e.Say(p, "", "", "orbit %s approved, report complete", geo.SideWord(e.F.PatternSide(e.Dep(p))))
	case "follow":
		if o == nil {
			e.Say(p, "", "", "unable, no radar contact")
			return
		}
		e.Say(p, "", "", "identified, traffic service, %sreport leaving the frequency%s", e.QnhText(), e.TrafficTail(p))
	case "sfo":
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return
		}
		e.SetArr(p, q)
		p.Phase, p.Overhead, p.Kind = model.PhInbound, true, "low"
		e.Say(p, "join", p.Rwy, "simulated flameout approved runway %s, %s%sreport high key", p.Rwy, e.WindText(), e.QnhText())
	case "highkey":
		e.SetArr(p, q)
		p.Phase = model.PhPattern
		e.Say(p, "join", p.Rwy, "roger, runway %s, report low key", p.Rwy)
	case "lowkey":
		e.SetArr(p, q)
		p.Overhead = false
		e.Runway.Landing(p, false)
	case "crossrwy":
		if o != nil && !o.Ground {
			e.Vectors.Inbound(p, q)
			return
		}
		rw := q.Runway
		if e.Ground.AskCross(p, rw) {
			return
		}
		if rw == "" {
			rw = e.Dep(p)
		}
		if t := e.RunwayBusy(p); t != nil {
			e.Say(p, "hold", rw, "hold short runway %s, %s on the runway", rw, traffic.SpokenType(t.Type))
			return
		}
		for _, end := range []string{e.F.RwyA, e.F.RwyB} {
			for _, t := range e.Others(p) {
				if l, d := t.Leg(e.F, end); l == "final" && d < 4*geo.Nm {
					e.Say(p, "hold", rw, "hold short runway %s, traffic %s", rw, model.FinalText(t, d))
					return
				}
			}
		}
		e.Say(p, "hold", rw, "cross runway %s, report vacated", rw)
	case "initial":
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return
		}
		e.SetArr(p, q)
		p.Overhead, p.Phase = true, model.PhPattern
		seq := "number 1"
		if n, a, _ := e.Sequence(p, p.Rwy, 1e9); a != nil {
			seq = e.FollowText(n, a, p.Rwy)
		}
		e.Say(p, "join", p.Rwy, "%s, %s break approved runway %s%s, report base", seq, geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy, e.FlightTail(p, "break"))
	case "break":
		e.SetArr(p, q)
		p.Phase = model.PhPattern
		e.Say(p, "", "", "roger, report base, check gear down")
	case "downwind", "base", "final":
		if p.Pad && air {
			e.Vectors.PadLand(p)
			return
		}
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return
		}
		if o != nil && q.Intent == "final" && (p.IFR.Fix || p.IFR.Talk) {
			if p.IFR.App == model.AppILS {
				e.Instruments.Established(p, o, true)
			}
			return
		}
		e.Vectors.LegReport(p, q)
	case "landing":
		if ground && p.Phase != model.PhCleared {
			e.Say(p, "", "", "you appear to be on the ground, say your request")
			return
		}
		if p.Pad && air {
			e.Vectors.PadLand(p)
			return
		}
		switch {
		case p.Phase == model.PhCleared && !q.Request:
		case p.Phase == model.PhPattern || p.Phase == model.PhCleared:
			e.Runway.Landing(p, false)
		default:
			if o != nil {
				arr, _ := e.Runways()
				if l, d := o.Leg(e.F, arr); l == "final" && d < 5*geo.Nm {
					e.SetArr(p, q)
					p.Phase = model.PhPattern
					e.Runway.Landing(p, false)
					return
				}
			}
			e.Vectors.Inbound(p, q)
		}
	case "goaround":
		if p.IFR.App != "" && air {
			e.Instruments.Missed(p, "roger, ")
			return
		}
		e.Runway.GoAround(p, "roger, ")
	case "abortapp":
		p.StopIFR(true)
		p.Vector, p.Pending, p.Extend = false, "", false
		p.Phase, p.Via, p.Overhead, p.From = model.PhInbound, "", false, ""
		e.Say(p, "", "", "roger, approach cancelled, say your intentions")
	case "vacated":
		if o != nil && o.OnRunway(e.F) {
			e.Say(p, "", "", "you appear to be still on the runway, report when vacated")
			return
		}
		e.Vectors.TaxiBack(p)
	case "leave":
		if p.Phase == model.PhLeft && !q.Request { // final goodbye: no reply
			p.Pre = ""
			return
		}
		if ground {
			e.Say(p, "", "", "frequency change approved, good day")
			return
		}
		p.Phase, p.Pending, p.Vector = model.PhLeft, "", false
		sq := ""
		if p.Code != "" && !p.CodeV { // end of radar service: common code
			sq = e.Regimes.SquawkVFR(p)
		}
		e.Say(p, "", "", "frequency change approved, %sresume own navigation, good day", sq)
	case "wind":
		if w := e.WindText(); w != "" {
			e.Say(p, "", "", "%s", model.Trim(w))
		} else {
			e.Say(p, "", "", "wind information not available")
		}
	case "altimeter":
		if e.QNH > 0 && strings.Contains(q.Norm, "qfe") { // pressure at airfield level
			e.Say(p, "", "", "%s", e.Press("QFE", "QFE", e.QNH-e.F.ElevFt/27.3))
		} else if w := e.QnhText(); w != "" {
			e.Say(p, "", "", "%s", model.Trim(w))
		} else {
			e.Say(p, "", "", "pressure information not available")
		}
	case "info":
		arr, dep := e.Runways()
		r := "runway in use " + arr
		if arr != dep {
			r = "landing runway " + arr + ", departure runway " + dep
		}
		name, _ := e.CurrentAtis()
		e.Say(p, "", "", "%s", model.Trim("information "+name+", "+r+", "+e.WindText()+e.WxText()+e.QnhText()))
	case "trafficq":
		e.Say(p, "", "", "%s", e.TrafficReport(p))
	case "sight":
		if p.Adv != "" {
			p.Visual[p.Adv] = e.Now()
		}
		e.Say(p, "", "", "roger, maintain visual separation")
	case "nocontact":
		t := e.Tr.Others[p.Adv]
		if t == nil || o == nil {
			e.Say(p, "", "", "roger")
			return
		}
		delete(p.Visual, p.Adv)
		e.Say(p, "", "", "roger, %s", e.TrafficText(o, t))
	case "navaid":
		e.Plans.Navaid(p, q, o)
	case "msa":
		e.SafeAlt(p)
	case "progressive":
		e.Ground.Direct(p)
	case "heading":
		if ground && o != nil && (p.Phase == model.PhTaxi || p.Phase == model.PhHold || p.Phase == model.PhRollout) {
			e.Ground.Direct(p)
			return
		}
		if o == nil {
			e.Say(p, "", "", "I do not have your position, proceed visually")
			return
		}
		if pt := e.F.Point(q.Point); pt != nil {
			e.Say(p, "vector", "", "%s", e.ToPoint(o, pt))
			return
		}
		v := e.F.Center().Sub(o.Pos)
		if v.Len() < 2*geo.Nm {
			e.Say(p, "", "", "the field is at your %s, %s", phrase.Clock(v.Hdg(), o.Trk), phrase.Miles(v.Len()))
			return
		}
		e.Say(p, "vector", "", "%s airfield heading %s, %s", e.F.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	case "mayday":
		arr, _ := e.Runways()
		if o != nil {
			// Most direct runway: the emergency comes before the wind.
			if d, c := e.F.Rel(e.F.Other(arr), o.Pos); d > 0 && math.Abs(c) < d {
				arr = e.F.Other(arr)
			}
		}
		if ground {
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
	case "pan":
		p.Kind, p.Overhead = "stop", false
		if ground {
			e.Say(p, "", "", "roger, say your intentions")
			return
		}
		e.SetArr(p, q)
		p.Phase = model.PhPattern
		e.Say(p, "join", p.Rwy, "roger, priority landing, straight-in approach runway %s, %sreport final", p.Rwy, e.WindText())
	case "divert":
		e.Vectors.WantDivert(p, q, o)
	case "fault":
		e.fault(p, q, o)
	case "split":
		e.Wing.Split(p, o)
	case "minfuel":
		e.Runway.MinFuel(p, q, o)
	case "unable":
		e.Say(p, "", "", "roger, say your intentions")
	case "disregard":
		e.Say(p, "", "", "roger")
	case "affirm", "negative", "ack":
		// Acknowledgement: normal radio silence.
	}
}
