package tower

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Runway clears takeoffs and landings.
type Runway struct {
	*desk.Desk
	Slotter *flightdata.Slotter
}

// TakeoffBlock says why a takeoff is impossible, and whether lining up is still
// allowed meanwhile.
func (e *Runway) TakeoffBlock(p *model.Pilot, rwy string) (why string, lineup bool) {
	lineup = true
	if t := e.Holder(); t != nil {
		return t.Kind().Spoken + " departing", false
	}
	if s := e.crossTraffic(p); s != "" {
		return s, false
	}
	if t := e.Slotter.SlotAhead(p); t != nil {
		return t.Kind().Spoken + " departing first", false
	}
	for _, t := range e.Others(p) {
		if t.OnRunway(e.F) {
			switch s, rolling := e.occupies(p, t, rwy); {
			case s != "" && !rolling:
				return s, false
			case why == "":
				why = s
			}
			continue
		}
		if s := e.landsFirst(t, rwy); s != "" {
			return s, false
		}
		if l, d := t.Leg(e.F, rwy); (l == "final" || l == "base") && t.Eta(d) < 180 {
			lineup = false
		}
		if why == "" && e.justDeparted(t, rwy) {
			why = t.Kind().Spoken + " departing"
		}
	}
	return why, lineup
}

// occupies says how an aircraft on the runway bothers a takeoff, "" if it does not.
// rolling: it is taking off or landing the same way and will soon be gone.
func (e *Runway) occupies(p *model.Pilot, t *traffic.Track, rwy string) (why string, rolling bool) {
	if e.Beside(p, t, rwy) {
		return "", false
	}
	if t.GS > 40 && math.Abs(geo.AngDiff(t.Trk, e.F.RwyHdg(rwy))) < 30 {
		return t.Moving(), true
	}
	why = t.Kind().Spoken + " on the runway"
	if o := e.Track(p); t.GS < 3 && o != nil && o.Ground && !desk.HeloPad(e.F, o) {
		why += ", report runway clear" // stopped: the pilot sees it better than we do
	}
	return why, false
}

// landsFirst names an aircraft too close to landing, from either side, for a takeoff.
func (e *Runway) landsFirst(t *traffic.Track, rwy string) string {
	opp := e.F.Other(rwy)
	if t.Touching(e.F, rwy) || t.Touching(e.F, opp) {
		return t.Kind().Spoken + " landing"
	}
	if l, d := t.Leg(e.F, rwy); (l == "final" || l == "base") && t.Eta(d) < 90 {
		return model.FinalText(t, d)
	}
	if l, d := t.Leg(e.F, opp); l == "final" && t.Eta(d) < 180 {
		return model.FinalText(t, d) + " runway " + opp
	}
	return ""
}

// justDeparted says whether an aircraft is still climbing just after the runway.
func (e *Runway) justDeparted(t *traffic.Track, rwy string) bool {
	d, c := e.F.Rel(rwy, t.Pos)
	return !t.Ground && -d > e.F.Length/2 && -d < e.F.Length+config.Runway.DepartureAhead && math.Abs(c) < config.Runway.DepartureAside && t.Agl(e.F) < 3000 &&
		math.Abs(geo.AngDiff(t.Trk, e.F.RwyHdg(rwy))) < 45
}

// LineWait gives the lined-up pilot time to say "ready for departure".
func (e *Runway) LineWait(p *model.Pilot) time.Duration {
	if p.Phase == model.PhLineup {
		return config.Runway.LineupWait
	}
	return config.Runway.ReadyWait
}

// LineUp has the aircraft line up; the takeoff clearance follows once it is aligned.
func (e *Runway) LineUp(p *model.Pilot) {
	p.Phase, p.Pending, p.ClearAt = model.PhLineup, "takeoff", time.Time{}
	bt := ""
	from := e.HoldPos(p, p.Rwy)
	if o := e.Track(p); o != nil {
		from = o.Pos
	}
	if d, _ := e.F.Rel(p.Rwy, from); -d > 600 {
		bt = "backtrack approved, "
	}
	e.Say(p, "lineup", p.Rwy, "runway %s, %sline up and wait", p.Rwy, bt)
}

func (e *Runway) ClearTakeoff(p *model.Pilot) {
	p.Phase, p.Pending, p.Rush = model.PhTakeoff, "", false
	if o := e.Track(p); desk.HeloPad(e.F, o) && !p.IFR.On {
		e.Say(p, "takeoff", "", "%scleared for takeoff from present position, remain clear of runway %s, report leaving the zone", e.WindText(), p.Rwy)
		return
	}
	bt, after := "", ""
	from := e.HoldPos(p, p.Rwy)
	if o := e.Track(p); o != nil {
		from = o.Pos
	}
	if d, _ := e.F.Rel(p.Rwy, from); -d > 600 {
		bt = "backtrack approved, "
	}
	if p.IFR.On {
		after = ", when airborne " + e.Handoff(p, station.Approach, "report passing 1000 feet")
	} else if x := e.localTail(p); x != "" {
		after = x
	} else if p.Circuits {
		after = fmt.Sprintf(", after departure %s-hand circuit, report downwind", geo.SideWord(e.F.PatternSide(p.Rwy)))
	} else if pt := e.F.Point(p.Exit); pt != nil {
		after = ", after departure proceed to point " + pt.Name
	}
	if p.Alerted != "" {
		p.Alerted = ""
		after += ", unrestricted climb approved"
	}
	e.Say(p, "takeoff", p.Rwy, "runway %s, %s%scleared for takeoff%s%s", p.Rwy, bt, e.WindText(), e.Wake(p, true)+e.FlightTail(p, "takeoff"), after)
}

// Landing gives the landing clearance or defers it.
func (e *Runway) Landing(p *model.Pilot, auto bool) {
	if p.CircleTo != "" { // the aircraft leaves this approach for the other runway
		if e.Once(p, "circle", config.Approach.ClimbOut) {
			e.Say(p, "join", p.Rwy, "continue approach runway %s, circle to runway %s, report breaking", p.Rwy, p.CircleTo)
		}
		return
	}
	o := e.Track(p)
	dist := config.Runway.AssumedFinal
	if o != nil {
		l, d := o.Leg(e.F, p.Rwy)
		if l != "" {
			dist = d
		} else {
			dd, _ := e.F.Rel(p.Rwy, o.Pos)
			dist = math.Max(math.Abs(dd), config.Runway.ShortestFinal)
		}
	}
	n, a, _ := e.Sequence(p, p.Rwy, dist)
	busy := e.RunwayBusy(p)
	again := !auto && p.Phase == model.PhCleared
	head := e.HeadOn(p)
	if a == nil && busy == nil && head == nil {
		p.Phase, p.Pending, p.Touched = model.PhCleared, "", false
		if again {
			e.Say(p, "land", p.Rwy, "roger, runway %s, %s", p.Rwy, e.ClearText(p))
			return
		}
		e.Say(p, "land", p.Rwy, "runway %s, %s%s%s, check gear down", p.Rwy, e.WindText(), e.ClearText(p), e.Wake(p, false)+e.FlightTail(p, ""))
		return
	}
	if auto && p.Pending == "landing" {
		return
	}
	p.Phase, p.Pending, p.ClearAt = model.PhPattern, "landing", time.Time{}
	switch {
	case head != nil:
		e.Say(p, "join", p.Rwy, "continue approach, traffic %s opposite direction", head.Kind().Spoken)
	case a != nil:
		e.Say(p, "join", p.Rwy, "continue approach, %s", e.FollowText(n, a, p.Rwy))
	default:
		e.Say(p, "join", p.Rwy, "continue approach runway %s, %s on the runway", p.Rwy, busy.Kind().Spoken)
	}
}

func (e *Runway) GoAround(p *model.Pilot, pre string) {
	if p.Rwy == "" {
		p.Rwy, _ = e.Runways()
	}
	p.CircleTo = ""
	p.Phase, p.Pending, p.Extend, p.Touched, p.From, p.GaAt = model.PhPattern, "", false, false, "", e.Now()
	e.Say(p, "goaround", p.Rwy, "%sgo around, climb %d feet, %s-hand circuit runway %s, report downwind", pre, e.F.CircuitFt, geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
}

// WhenVacated: only leave tower once the runway is vacated.
func (e *Runway) WhenVacated(p *model.Pilot) string {
	s := e.Handoff(p, station.Ground, "report runway vacated")
	if strings.HasPrefix(s, "contact ") {
		return "when vacated " + s
	}
	return s
}

// Vacate picks the runway exit after a landing.
func (e *Runway) Vacate(rwy string) string {
	far, near := e.F.Other(rwy), rwy
	d, c := e.F.Rel(rwy, e.F.HoldPos(far))
	n := e.F.HoldName[e.F.Idx(far)]
	if n == "" {
		return "vacate when able"
	}
	if -d < 1000 { // both exits are behind
		return "backtrack approved, vacate via " + n
	}
	side := "right"
	if c < 0 {
		side = "left"
	}
	if d2, _ := e.F.Rel(rwy, e.F.HoldPos(near)); -d2 > 1000 && e.F.HoldName[e.F.Idx(near)] != "" && e.F.HoldName[e.F.Idx(near)] != n {
		return fmt.Sprintf("vacate %s via %s or %s", side, e.F.HoldName[e.F.Idx(near)], n)
	}
	return "vacate " + side + " via " + n
}

// WhenReady specifies when to call, if another position takes over.
func (e *Runway) WhenReady(p *model.Pilot) string {
	if p.Svc == station.Ground {
		return " when ready"
	}
	return ""
}

// localTail repeats the local departure in the takeoff clearance.
func (e *Runway) localTail(p *model.Pilot) string {
	pr := e.F.LocalFor(p.Local, false, p.Rwy)
	if p.Local == "" || pr == nil {
		return ""
	}
	return ", " + pr.Name + " departure, report airborne"
}

// crossTraffic: an aircraft is rolling or landing on a runway that crosses yours.
func (e *Runway) crossTraffic(p *model.Pilot) string {
	for _, s := range e.F.Strips {
		if s == e.F || !e.F.Crosses(s) {
			continue
		}
		for _, t := range e.Others(p) {
			x := *t // in the other runway's frame
			x.Pos = s.Local(e.F.Geo(t.Pos))
			if x.OnRunway(s) && x.GS > 30 {
				return t.Kind().Spoken + " on crossing runway"
			}
			for _, r := range []string{s.RwyA, s.RwyB} {
				if l, d := x.Leg(s, r); l == "final" && x.Eta(d) < 60 {
					return t.Kind().Spoken + " landing on crossing runway " + r
				}
			}
		}
	}
	return ""
}

// lined returns the runway of the airfield you are actually lined up with.
func (e *Runway) lined(o *traffic.Track) (*geo.Airfield, string) {
	var bs *geo.Airfield
	br, bc := "", 90.0
	for _, s := range e.F.Strips {
		x := *o
		x.Pos = s.Local(e.F.Geo(o.Pos))
		for _, r := range []string{s.RwyA, s.RwyB} {
			if l, d := x.Leg(s, r); l == "final" && d > config.Runway.LinedFrom && d < config.Runway.LinedTo && math.Abs(geo.AngDiff(o.Trk, s.RwyHdg(r))) < 8 {
				if _, c := s.Rel(r, x.Pos); math.Abs(c) < bc {
					bs, br, bc = s, r, math.Abs(c)
				}
			}
		}
	}
	return bs, br
}

// stripBusy tells who prevents crossing a runway.
func (e *Runway) stripBusy(p *model.Pilot, s *geo.Airfield) string {
	for _, t := range e.Others(p) {
		x := *t
		x.Pos = s.Local(e.F.Geo(t.Pos))
		if x.OnRunway(s) && x.GS > 5 {
			return t.Kind().Spoken + " on the runway"
		}
		for _, r := range []string{s.RwyA, s.RwyB} {
			if l, d := x.Leg(s, r); l == "final" && d < config.Runway.BusyFinal {
				return model.FinalText(&x, d)
			}
		}
	}
	if s == e.F {
		if t := e.Holder(); t != nil && t.ID != p.ID {
			return t.Kind().Spoken + " on the runway"
		}
	}
	return ""
}

// Wake adds the turbulence warning behind a heavy that has just departed or is
// landing ahead.
func (e *Runway) Wake(p *model.Pilot, dep bool) string {
	o := e.Track(p)
	for _, t := range e.Others(p) {
		if !t.Heavy() {
			continue
		}
		d, c := e.F.Rel(p.Rwy, t.Pos)
		switch {
		case t.Ground && t.OnRunway(e.F) || !t.Ground && d < 0 && -d < config.Spacing.WakeAhead && math.Abs(c) < config.Spacing.WakeAside && t.Agl(e.F) < 6000 && math.Abs(geo.AngDiff(t.Trk, e.F.RwyHdg(p.Rwy))) < 60:
			return ", caution wake turbulence, departing " + t.Kind().Spoken
		case !dep && !t.Ground && o != nil:
			if l, x := t.Leg(e.F, p.Rwy); l == "final" {
				if y, _ := e.F.Rel(p.Rwy, o.Pos); x < y {
					return ", caution wake turbulence, " + t.Kind().Spoken + " ahead"
				}
			}
		}
	}
	return ""
}

// MinFuel: minimum fuel. This is not an emergency: no automatic priority, but no
// detour either.
func (e *Runway) MinFuel(p *model.Pilot, q nlu.Parsed, o *traffic.Track) {
	if o != nil && o.Ground {
		e.Say(p, "", "", "roger, say your intentions")
		return
	}
	switch p.Phase {
	case model.PhInbound, model.PhPattern, model.PhCleared:
		p.Overhead, p.Circuits, p.Kind = false, false, "stop"
		if p.Phase == model.PhCleared {
			e.Say(p, "", "", "roger minimum fuel, you are cleared to land runway %s", p.Rwy)
			return
		}
		if o == nil {
			e.Say(p, "", "", "roger minimum fuel, no delay expected")
			return
		}
		d := o.Pos.Sub(e.F.Center()).Len()
		n, a, _ := e.Sequence(p, p.Rwy, d)
		if a != nil {
			e.Say(p, "", "", "roger minimum fuel, number %d behind %s, declare emergency if unable to accept the delay", n, a.Kind().Spoken)
			return
		}
		e.Say(p, "", "", "roger minimum fuel, number 1, no delay expected, continue")
	default:
		e.SetArr(p, q)
		p.Phase, p.Via, p.ViaAt, p.Kind = model.PhInbound, "", time.Time{}, "stop"
		dir := ""
		if o != nil {
			v := e.F.Center().Sub(o.Pos)
			dir = "field heading " + e.Mag(v.Hdg()) + ", " + phrase.Miles(v.Len()) + ", "
		}
		e.Say(p, "join", p.Rwy, "roger minimum fuel, no delay expected, %srunway %s, %sreport 5 mile final", dir, p.Rwy, e.WindText())
	}
}
