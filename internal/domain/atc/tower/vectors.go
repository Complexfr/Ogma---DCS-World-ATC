package tower

import (
	"fmt"
	"math"
	"strings"
	"time"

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

// arrival: tower takes charge of an aircraft handed off by approach.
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
	if l, _ := o.Leg(e.F, p.Rwy); l == "final" && d < 5*geo.Nm {
		e.Runway.Landing(p, false)
		return
	}
	n, a, _ := e.Sequence(p, p.Rwy, math.Max(d, geo.Nm))
	rep := 5
	if d < 6.5*geo.Nm {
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

func (e *Vectors) Inbound(p *model.Pilot, q nlu.Parsed) {
	o := e.Track(p)
	p.StopIFR(true)
	if o != nil && o.Ground {
		e.Say(p, "", "", "you appear to be on the ground, say your request")
		return
	}
	e.SetArr(p, q)
	if p.Pad = o != nil && model.Helo(o.Type) && q.Runway == "" && !q.Circuits && !p.Overhead; p.Pad {
		e.padInbound(p, o)
		return
	}
	if q.Circuits {
		p.Circuits, p.Kind = true, "tg"
	}
	p.Phase, p.Pending, p.Vector = model.PhInbound, "", false
	e.VfrNotice(p, true)
	info := e.WindText() + e.QnhText()
	if o != nil && o.AltFt > float64(e.Ta()) && e.TlText() != "" && e.Once(p, "tldown", 3*time.Minute) {
		info += e.TlText() + ", "
	}
	dist := q.Dist * geo.Nm
	if o != nil {
		dist = o.Pos.Sub(e.F.Center()).Len()
		was := p.Via
		p.Via = ""
		if pt := e.entry(p.Rwy, q.Point, o); pt != nil && !strings.Contains(q.Norm, "straightin") {
			p.Via, p.ViaAt = pt.Key, time.Time{}
			if was == pt.Key {
				e.Say(p, "join", p.Rwy, "roger, proceed to %s, report point %s", e.ToPoint(o, pt), pt.Name)
				return
			}
			e.Say(p, "join", p.Rwy, "runway %s, %senter the control zone via %s, %d feet or below, report point %s%s", p.Rwy, info, e.ToPoint(o, pt), e.F.MaxFt, pt.Name, e.TrafficTail(p))
			return
		}
	}
	if dist > 15*geo.Nm {
		hdg := ""
		if o != nil {
			hdg = "proceed heading " + e.Mag(e.F.Center().Sub(o.Pos).Hdg()) + ", "
		}
		e.Say(p, "join", p.Rwy, "roger, runway %s, %s%sreport 10 miles", p.Rwy, info, hdg)
		return
	}
	zone := ""
	if dist > 4*geo.Nm {
		zone = fmt.Sprintf("enter the control zone %d feet or below, ", e.F.MaxFt)
	}
	if p.Overhead {
		e.Say(p, "join", p.Rwy, "overhead approach approved runway %s, %s%d feet, %s%s", p.Rwy, info, e.F.CircuitFt, e.Handoff(p, station.Tower, "report 5 mile initial"), e.TrafficTail(p))
		return
	}
	join := fmt.Sprintf("join %s downwind", geo.SideWord(e.F.PatternSide(p.Rwy)))
	rep := "report downwind"
	if o != nil {
		d, c := e.F.Rel(p.Rwy, o.Pos)
		s := e.F.PatternSide(p.Rwy)
		wrong := false
		if math.Abs(c) > 0.7*geo.Nm {
			wrong = float64(s)*c < 0 && !e.F.CircuitBoth(p.Rwy)
			if !wrong {
				s = int(math.Copysign(1, c))
			}
		}
		switch {
		case d > 2*geo.Nm && math.Abs(c) < 0.6*d:
			join, rep = "straight-in approach", "report 3 mile final"
		case wrong:
			join = "cross overhead, join " + geo.SideWord(s) + " downwind"
		case d > 1*geo.Nm:
			join, rep = "join "+geo.SideWord(s)+" base", "report base"
		default:
			join = "join " + geo.SideWord(s) + " downwind"
		}
	}
	e.Say(p, "join", p.Rwy, "%s%s runway %s, %s%s%s", zone, join, p.Rwy, info, e.Handoff(p, station.Tower, rep), e.TrafficTail(p))
}

func (e *Vectors) LegReport(p *model.Pilot, q nlu.Parsed) {
	e.SetArr(p, q)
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
			if d > 7*geo.Nm {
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
			dist = 6 * geo.Nm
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

// vector computes the next heading. The path stays over the sea.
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
	lead := math.Max(1.2*geo.Nm, o.GS*geo.Kt*22) // turn anticipation
	if d > 5*geo.Nm && ac < lead && d < 25*geo.Nm {
		p.Vector, p.Phase = false, model.PhPattern
		h := crs
		if ac > 0.25*geo.Nm {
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
	if d >= 7.5*geo.Nm || p.VecStage == 1 && d > 6*geo.Nm {
		p.VecStage = 1
		h = crs - side*90
		if d > 14*geo.Nm { // far away: direct heading to the centreline at 9 miles
			h = e.F.From(p.Rwy, 9*geo.Nm, 0).Sub(o.Pos).Hdg()
		}
	} else {
		p.VecStage = 0
		h = e.F.From(p.Rwy, 9*geo.Nm, side*math.Max(4*geo.Nm, math.Min(ac, 6*geo.Nm))).Sub(o.Pos).Hdg()
	}
	h = geo.Norm360(h) // a negative heading would be taken for "no heading given"
	now := e.Now()
	if p.VecHdg >= 0 && (math.Abs(geo.AngDiff(h, p.VecHdg)) < 12 || now.Sub(p.VecAt) < 15*time.Second) {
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

// autoFinal handles a pilot on final who has no clearance yet.
func (e *Vectors) AutoFinal(p *model.Pilot, o *traffic.Track, quiet bool) {
	if p.Rwy == "" || o.Ground {
		return
	}
	l, d := o.Leg(e.F, p.Rwy)
	if l != "final" {
		return
	}
	if p.Svc == station.Approach {
		if quiet && d < 8*geo.Nm && e.Once(p, "handoff", time.Minute) {
			e.Wrong(p, station.Tower)
		}
		return
	}
	busy := e.RunwayBusy(p)
	if d < 0.6*geo.Nm && o.Agl(e.F) < 700 && (busy != nil || e.HeadOn(p) != nil) {
		if p.GaAt.IsZero() || e.Now().Sub(p.GaAt) > 25*time.Second { // allow time to climb back
			e.Runway.GoAround(p, "")
		}
		return
	}
	if e.Now().Sub(p.GaAt) < 25*time.Second {
		return
	}
	if _, a, gap := e.Sequence(p, p.Rwy, d); a != nil && gap < 1.2*geo.Nm && a.GS < o.GS-15 && quiet && e.Once(p, "slow", 40*time.Second) {
		if gap < 0.6*geo.Nm {
			e.Runway.GoAround(p, "too close to preceding traffic, ")
			return
		}
		e.Say(p, "", "", "reduce to minimum approach speed, preceding %s %d knots slower", traffic.SpokenType(a.Type), phrase.Round(o.GS-a.GS, 10))
		return
	}
	if p.Overhead && o.Agl(e.F) > 1100 {
		return // overhead pass before the break
	}
	if quiet && (p.Pending == "landing" || d < 2.2*geo.Nm && o.Agl(e.F) < 2000) {
		e.Runway.Landing(p, true)
	}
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
	if e.Busy() || f == e.F.Main() || d > 80*geo.Nm || o.Pos.Sub(e.F.Center()).Len()-d < 2*geo.Nm {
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
		if o.Pos.Sub(pt.Pos).Len() < 2.5*geo.Nm || d < pt.Pos.Sub(c).Len() {
			return nil
		}
		return pt
	}
	if d < 4*geo.Nm {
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
	if best == nil || bd > 1.35*d+geo.Nm || o.Pos.Sub(best.Pos).Len() < 2*geo.Nm || d < best.Pos.Sub(c).Len() {
		return nil
	}
	return best
}

// wantDivert: the pilot cannot or will not land here.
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
	if d := e.F.Parking.Sub(e.Track(p).Pos).Len(); d > 3*geo.Nm {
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

// guidable switches to the opposite runway if it is the only one that allows radar guidance.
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

// local handles a named departure or recovery. True if the message was handled.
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
