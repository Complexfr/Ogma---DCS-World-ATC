package tower

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Vectors brings arrivals to the runway.
type Vectors struct {
	*desk.Desk
	Runway  *Runway
	Ground  *Ground
	Diverts *Diverts
}

// Arrival: tower takes charge of an aircraft handed off by approach.
func (e *Vectors) Arrival(p *model.Pilot, q nlu.Parsed) {
	o := e.Track(p)
	if o == nil || o.Ground || p.Phase != model.PhPattern || p.Rwy == "" {
		q.Intent = "inbound"
		e.Inbound(p, q)
		return
	}
	if q.Kind != "" {
		p.Kind = q.Kind
	}
	d, _ := e.F.Rel(p.Rwy, o.Pos)
	if l, _ := o.Leg(e.F, p.Rwy); l == "final" && d < config.Vectors.AlreadyFinal {
		e.Runway.Landing(p, false)
		return
	}
	n, a, _ := e.Sequence(p, p.Rwy, math.Max(d, config.Vectors.NearestTurn))
	rep := 5
	if d < config.Vectors.CallAt3 {
		rep = 3
	}
	e.Say(p, "join", p.Rwy, "continue visual approach runway %s, %s%s, report %d mile final", p.Rwy, e.WindText(), e.FollowText(n, a, p.Rwy), rep)
}

func (e *Vectors) TaxiBack(p *model.Pilot) {
	if o := e.Track(p); o != nil && !o.Ground {
		e.Say(p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	p.Phase, p.Pending, p.Rwy, p.Circuits, p.Overhead = model.PhNew, "", "", false, false
	e.Say(p, "taxi", "", "taxi to parking%s, good day", e.Ground.ParkRoute(p))
	p.LastRwy = ""
}

func (e *Vectors) LegReport(p *model.Pilot, q nlu.Parsed) {
	e.SetArr(p, q)
	if q.Request && q.Intent == "downwind" && e.toDownwind(p, q) {
		return
	}
	p.Vector, p.Overhead, p.Via = false, false, ""
	o := e.Track(p)
	if q.Intent == "final" && p.Phase == model.PhCleared {
		e.Runway.Landing(p, false)
		return
	}
	p.Phase = model.PhPattern
	if q.Intent == "final" {
		if o != nil {
			d, _ := e.F.Rel(p.Rwy, o.Pos)
			if d > config.Vectors.LongCall {
				e.Say(p, "join", p.Rwy, "roger, continue approach runway %s, report 3 mile final", p.Rwy)
				return
			}
		}
		e.Runway.Landing(p, false)
		return
	}
	next := "report base"
	if q.Intent == "base" {
		next = "report final"
	}
	seq := "number 1"
	if o != nil {
		_, dist := o.Leg(e.F, p.Rwy)
		if dist == 0 {
			dist = config.Vectors.BaseLength
		}
		n, a, _ := e.Sequence(p, p.Rwy, dist)
		seq = e.FollowText(n, a, p.Rwy)
		if q.Intent == "downwind" {
			if t := e.Squeeze(p, o); t != nil {
				p.Extend = true
				_, d := t.Leg(e.F, p.Rwy)
				e.Say(p, "join", p.Rwy, "extend downwind, number %d, traffic %s, I will call your base", max(n, 2), model.FinalText(t, d))
				return
			}
		}
	}
	e.Say(p, "join", p.Rwy, "runway %s, %s, %s", p.Rwy, seq, next)
}

// toDownwind answers a request to join downwind directly. False if the aircraft is already there.
func (e *Vectors) toDownwind(p *model.Pilot, q nlu.Parsed) bool {
	o := e.Track(p)
	if o != nil {
		if l, _ := o.Leg(e.F, p.Rwy); l == "downwind" {
			return false
		}
		if o.Pos.Sub(e.F.Center()).Len() > config.Circuit.Area {
			e.Inbound(p, q)
			return true
		}
	}
	p.Phase, p.Via, p.Overhead, p.Vector, p.Pending = model.PhInbound, "", false, false, ""
	e.Say(p, "join", p.Rwy, "roger, %s runway %s, %d feet, report downwind", e.joinDownwind(p, o), p.Rwy, e.F.CircuitFt)
	return true
}

// ---- Radar vectors to a visual final ----------------------------------

func (e *Vectors) WantVectors(p *model.Pilot, q nlu.Parsed) {
	o := e.Track(p)
	p.StopIFR(true)
	if o == nil {
		e.Say(p, "", "", "unable vectors, no radar contact, join V F R and report downwind")
		p.Phase = model.PhInbound
		return
	}
	if o.Ground {
		e.Say(p, "", "", "you appear to be on the ground, say your request")
		return
	}
	e.SetArr(p, q)
	e.Guidable(p, q)
	if !e.F.CanVector(p.Rwy) {
		to := "the field heading " + e.Mag(e.F.Center().Sub(o.Pos).Hdg())
		p.Phase = model.PhInbound
		if pt := e.entry(p.Rwy, "", o); pt != nil {
			p.Via, p.ViaAt = pt.Key, time.Time{}
			e.Say(p, "join", p.Rwy, "unable vectors runway %s, remain V F R, proceed to %s, report point %s", p.Rwy, e.ToPoint(o, pt), pt.Name)
			return
		}
		e.Say(p, "", "", "unable vectors runway %s, remain V F R, proceed to %s, report downwind", p.Rwy, to)
		return
	}
	if to := e.LandSide(p, o); to != "" {
		e.Say(p, "vector", "", "unable vectors in your sector due to terrain, own navigation to %s, then request vectors again", to)
		return
	}
	p.Via = ""
	p.Phase, p.Vector, p.VecAt, p.VecStage, p.VecAlt, p.VecHdg = model.PhInbound, true, time.Time{}, 0, 0, -1
	e.Vector(p, o, "radar contact, vectors for visual approach runway "+p.Rwy+", ")
}

// Vector computes the next heading. The path stays over the sea.
func (e *Vectors) Vector(p *model.Pilot, o *traffic.Track, pre string) {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	crs := e.F.RwyHdg(p.Rwy)
	if e.Now().Before(p.IFR.Out) {
		if pre != "" {
			p.VecHdg, p.VecAlt, p.VecAt = geo.Norm360(crs+180), e.VecFt(3000), e.Now()
			e.Say(p, "vector", "", "%s%s, climb %s", pre, e.Turn(o, p.VecHdg), e.SafeLvl(p.VecAlt))
		}
		return
	}
	side := 1.0
	if c < 0 {
		side = -1
	}
	ac := math.Abs(c)
	lead := math.Max(config.Vectors.TurnLead, o.GS*geo.Kt*22) // turn anticipation
	if d > config.Vectors.InterceptFrom && ac < lead && d < config.Vectors.InterceptTo {
		p.Vector, p.Phase = false, model.PhPattern
		h := crs
		if ac > config.Vectors.OnCourse {
			h = geo.Norm360(crs - side*30)
		}
		if p.IFR.App != "" {
			p.Phase = model.PhInbound
			e.ifrFix(p, o, h)
			return
		}
		e.Say(p, "vector", p.Rwy, "%s%s, descend %s, cleared visual approach runway %s, %s", pre, e.Turn(o, h), e.InterceptText(p, o), p.Rwy, e.Handoff(p, station.Tower, "report 5 mile final"))
		return
	}
	var h float64
	alt := e.VecFt(3000)
	if d >= config.Vectors.DownwindLong || p.VecStage == 1 && d > config.Vectors.DownwindShort {
		p.VecStage = 1
		h = crs - side*90
		if d > config.Vectors.FarAway { // far away: direct heading to the centreline at 9 miles
			h = e.F.From(p.Rwy, config.Vectors.LongFinal, 0).Sub(o.Pos).Hdg()
		}
	} else {
		p.VecStage = 0
		h = e.F.From(p.Rwy, config.Vectors.LongFinal, side*math.Max(config.Vectors.OffsetMin, math.Min(ac, config.Vectors.OffsetMax))).Sub(o.Pos).Hdg()
	}
	h = geo.Norm360(h) // a negative heading would be taken for "no heading given"
	now := e.Now()
	if p.VecHdg >= 0 && (math.Abs(geo.AngDiff(h, p.VecHdg)) < 12 || now.Sub(p.VecAt) < config.Vectors.HeadingEvery) {
		return
	}
	alt = e.Mva(o, h, alt)
	p.VecAt, p.VecHdg = now, h
	av := ""
	if p.VecAlt != alt {
		p.VecAlt = alt
		av = ", altitude " + e.SafeLvl(alt)
		if x := e.LevelDown(p, o, alt); strings.Contains(pre, model.Trim(e.QnhText())) {
			av += strings.Replace(x, ", "+model.Trim(e.QnhText()), "", 1) // pressure already said
		} else {
			av += x
		}
	}
	e.Say(p, "vector", "", "%s%s%s", pre, e.Turn(o, h), av)
}

// AutoFinal handles a pilot on final who has no clearance yet.
func (e *Vectors) AutoFinal(p *model.Pilot, o *traffic.Track, quiet bool) {
	if p.Rwy == "" || o.Ground {
		return
	}
	l, d := o.Leg(e.F, p.Rwy)
	if l != "final" {
		return
	}
	if p.Svc == station.Approach {
		e.finalToTower(p, d, quiet)
		return
	}
	if e.blockedShort(p, o, d) || e.Now().Sub(p.GaAt) < config.Runway.AfterGoAround || e.catchingUp(p, o, d, quiet) {
		return
	}
	if p.Overhead && o.Agl(e.F) > 1100 {
		return // overhead pass before the break
	}
	if quiet && (p.Pending == "landing" || d < config.Circuit.LandingCall && o.Agl(e.F) < 2000) {
		e.Runway.Landing(p, true)
	}
}

// finalToTower sends a pilot on final to the tower.
func (e *Vectors) finalToTower(p *model.Pilot, d float64, quiet bool) {
	if quiet && d < config.Circuit.ToTower && e.Once(p, "handoff", config.Talk.HandoffEvery) {
		e.Wrong(p, station.Tower)
	}
}

// blockedShort sends an aircraft around when the runway is still busy at the last moment.
// True if it is: nothing else to do.
func (e *Vectors) blockedShort(p *model.Pilot, o *traffic.Track, d float64) bool {
	busy := e.RunwayBusy(p)
	if d >= config.Runway.LastMoment || o.Agl(e.F) >= config.Runway.LastMomentUnder || busy == nil && e.HeadOn(p) == nil {
		return false
	}
	if p.GaAt.IsZero() || e.Now().Sub(p.GaAt) > config.Runway.AfterGoAround { // allow time to climb back
		e.Runway.GoAround(p, "")
	}
	return true
}

// catchingUp slows down an aircraft faster than the one it follows, or sends it around if
// it is too close. True if a message has been said.
func (e *Vectors) catchingUp(p *model.Pilot, o *traffic.Track, d float64, quiet bool) bool {
	_, a, gap := e.Sequence(p, p.Rwy, d)
	if a == nil || gap >= config.Spacing.CatchingUp || a.GS >= o.GS-15 || !quiet || !e.Once(p, "slow", config.Spacing.SlowEvery) {
		return false
	}
	if gap < config.Spacing.TooClose {
		e.Runway.GoAround(p, "too close to preceding traffic, ")
		return true
	}
	e.Say(p, "", "", "reduce to minimum approach speed, preceding %s %d knots slower", a.Kind().Spoken, phrase.Round(o.GS-a.GS, 10))
	return true
}

// Follow picks the nearest airfield as long as no contact is in progress.
func (e *Vectors) Follow() bool {
	o := e.Tr.Own
	if o == nil {
		return false
	}
	lat, lon := e.F.Geo(o.Pos)
	f, d := geo.NearestMap(lat, lon, e.Theatre.Map, e.F.Map)
	if e.Theatre.Map != "" && e.F.Map != e.Theatre.Map && f.Map == e.Theatre.Map && (e.Theatre.Sure || !e.Busy()) {
		e.SetField(f) // wrong map: every frequency would be wrong
		return true
	}
	if e.Busy() || f == e.F.Main() || d > config.Circuit.OtherField || o.Pos.Sub(e.F.Center()).Len()-d < config.Circuit.OtherCloser {
		return false
	}
	e.SetField(f)
	return true
}

// entry picks the zone entry point, or nil if the pilot can join directly.
func (e *Vectors) entry(rwy, asked string, o *traffic.Track) *geo.Point {
	c := e.F.Center()
	d := o.Pos.Sub(c).Len()
	if pt := e.F.Point(asked); pt != nil && e.F.Allowed(*pt, rwy) {
		if o.Pos.Sub(pt.Pos).Len() < config.Circuit.OverPoint || d < pt.Pos.Sub(c).Len() {
			return nil
		}
		return pt
	}
	if d < config.Circuit.CloseIn {
		return nil
	}
	var best *geo.Point
	bd := math.Inf(1)
	for i := range e.F.Points {
		pt := &e.F.Points[i]
		if !e.F.Allowed(*pt, rwy) {
			continue
		}
		if x := o.Pos.Sub(pt.Pos).Len() + pt.Pos.Sub(c).Len(); x < bd {
			best, bd = pt, x
		}
	}
	if best == nil || bd > 1.35*d+config.Circuit.DetourMargin || o.Pos.Sub(best.Pos).Len() < config.Circuit.PointReached || d < best.Pos.Sub(c).Len() {
		return nil
	}
	return best
}

// WantDivert: the pilot cannot or will not land here.
func (e *Vectors) WantDivert(p *model.Pilot, q nlu.Parsed, o *traffic.Track) {
	if o == nil || o.Ground {
		e.Say(p, "", "", "say your request")
		return
	}
	not := e.F.Main()
	if strings.Contains(q.Norm, "nearest") || strings.Contains(q.Norm, "closest") {
		not = nil
	}
	f, _ := e.Diverts.Divert(o, not)
	if f == e.F.Main() {
		p.Phase = model.PhLeft
		e.Inbound(p, nlu.Parsed{Intent: "inbound", Request: true, Norm: "inbound"})
		return
	}
	p.StopIFR(true)
	p.Phase, p.Pending, p.Vector, p.Via = model.PhLeft, "", false, ""
	if p.IFR.On {
		p.IFR.Dest = f
	}
	e.Say(p, "contact", "", "diversion approved, %s", e.Diverts.DivertText(f, o))
}

func (e *Vectors) padInbound(p *model.Pilot, o *traffic.Track) {
	p.Phase, p.Pending, p.Vector, p.Via = model.PhInbound, "", false, ""
	v := e.F.Parking.Sub(o.Pos)
	cross := ""
	// Is the ramp on the other side of the runway?
	_, a := e.F.Rel(e.F.RwyA, o.Pos)
	_, b := e.F.Rel(e.F.RwyA, e.F.Parking)
	if a*b < 0 && math.Abs(a) > 100 {
		cross = ", cross the runway midfield at 500 feet"
	}
	e.Say(p, "join", "", "proceed direct to the apron, heading %s, %s, 500 feet above the field or below%s, %s%s%s%s", e.Mag(v.Hdg()), phrase.Miles(v.Len()), cross, e.WindText(), e.QnhText(), e.Handoff(p, station.Tower, "report short final for the apron"), e.TrafficTail(p))
}

func (e *Vectors) PadLand(p *model.Pilot) {
	if d := e.F.Parking.Sub(e.Track(p).Pos).Len(); d > config.Circuit.ParkingFar {
		e.Say(p, "", "", "continue to the apron, %s, report short final", phrase.Miles(d))
		return
	}
	p.Pad, p.Phase = false, model.PhNew
	e.Say(p, "land", "", "%sland on the apron at your own discretion, remain clear of runway %s, report on the ground", e.WindText(), p.Rwy)
}

// TailMax: tailwind accepted for a guided approach to the runway opposite the one
// in use. Higher when the weather rules out finishing visually.
func (e *Vectors) TailMax() float64 {
	if e.Imc() {
		return 10
	}
	return 5
}

// Guidable switches to the opposite runway if it is the only one that allows radar guidance.
func (e *Vectors) Guidable(p *model.Pilot, q nlu.Parsed) {
	other := e.F.Other(p.Rwy)
	if q.Runway == "" && !e.F.CanVector(p.Rwy) && e.F.CanVector(other) && e.Tail(other) <= e.TailMax() {
		p.Rwy = other
	}
}

// ifrFix gives the last heading to the final course.
func (e *Vectors) ifrFix(p *model.Pilot, o *traffic.Track, h float64) {
	p.Vector, p.IFR.Fix = false, true
	p.VecHdg = h
	if p.IFR.App == model.AppILS {
		e.Say(p, "vector", p.Rwy, "%s, descend %s, cleared I L S approach runway %s, report established", e.Turn(o, h), e.InterceptText(p, o), p.Rwy)
		return
	}
	e.Say(p, "vector", p.Rwy, "%s, descend %s, precision radar approach runway %s, check gear, do not acknowledge further instructions", e.Turn(o, h), e.InterceptText(p, o), p.Rwy)
}

// Local handles a named departure or recovery. True if the message was handled.
func (e *Vectors) Local(p *model.Pilot, q nlu.Parsed, o *traffic.Track) bool {
	name, rec := q.Local, q.LocalRec
	ground := o != nil && o.Ground
	if q.Intent != "local" {
		if name != "" && !rec && ground {
			p.Local = name
		}
		return false
	}
	if name == "" {
		rec = !ground && !strings.Contains(q.Norm, "departure")
	}
	arr, dep := e.Runways()
	rwy := dep
	if rec {
		rwy = arr
	}
	if q.Runway != "" {
		rwy = q.Runway
	} else if p.Rwy != "" && (rec == !ground) {
		rwy = p.Rwy
	}
	kind := "departure"
	if rec {
		kind = "recovery"
	}
	if name == "" {
		if l := e.F.LocalNames(rec, rwy); l != "" {
			e.Say(p, "", "", "runway %s in use, %s available, %s", rwy, kind, l)
		} else {
			e.Say(p, "", "", "no published %s for runway %s", kind, rwy)
		}
		return true
	}
	pr := e.F.LocalFor(name, rec, rwy)
	switch {
	case pr == nil:
		if l := e.F.LocalNames(rec, rwy); l != "" {
			e.Say(p, "", "", "unable %s %s, runway %s in use, %s available, %s", name, kind, rwy, kind, l)
		} else {
			e.Say(p, "", "", "unable %s %s, runway %s in use", name, kind, rwy)
		}
	case !rec:
		p.Local = pr.Name
		text := fmt.Sprintf("%s departure approved runway %s, %s", pr.Name, rwy, pr.Text)
		if ground && (p.Phase == model.PhNew || p.Phase == model.PhStart) && strings.Contains(q.Norm, "taxi") && !strings.Contains(q.Norm, "after") {
			p.Rwy = rwy
			p.Pre = text + ", "
			q.Intent = "taxi"
			e.Ground.Taxi(p, q)
			return true
		}
		e.Say(p, "local", rwy, "%s", text)
	default:
		if ground {
			e.Say(p, "", "", "you appear to be on the ground, say your request")
			return true
		}
		p.StopIFR(true)
		p.Rwy, p.Phase, p.Pending, p.Vector = rwy, model.PhInbound, "", false
		p.Overhead = !strings.Contains(q.Norm, "straightin")
		rep := "report 10 miles"
		p.Via = ""
		if pt := e.F.Point(strings.ToLower(pr.Report)); pt != nil {
			p.Via, p.ViaAt, rep = pt.Key, time.Time{}, "report point "+pt.Name
		}
		e.Say(p, "join", rwy, "%s recovery approved runway %s, %s%s%s, %s%s", pr.Name, rwy, e.WindText(), e.QnhText(), pr.Text, rep, e.TrafficTail(p))
	}
	return true
}
