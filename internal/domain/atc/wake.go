package atc

import (
	"math"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Wake adds the turbulence warning behind a heavy that has just departed or is
// landing ahead.
func (e *Engine) Wake(p *Pilot, dep bool) string {
	o := e.track(p)
	for _, t := range e.Others(p) {
		if !t.Heavy() {
			continue
		}
		d, c := e.F.Rel(p.Rwy, t.Pos)
		switch {
		case t.Ground && t.OnRunway(e.F) || !t.Ground && d < 0 && -d < 8*geo.Nm && math.Abs(c) < 2*geo.Nm && t.Agl(e.F) < 6000 && math.Abs(geo.AngDiff(t.Trk, e.F.RwyHdg(p.Rwy))) < 60:
			return ", caution wake turbulence, departing " + traffic.SpokenType(t.Type)
		case !dep && !t.Ground && o != nil:
			if l, x := t.Leg(e.F, p.Rwy); l == "final" {
				if y, _ := e.F.Rel(p.Rwy, o.Pos); x < y {
					return ", caution wake turbulence, " + traffic.SpokenType(t.Type) + " ahead"
				}
			}
		}
	}
	return ""
}

// minFuel: minimum fuel. This is not an emergency: no automatic priority, but no
// detour either.
func (e *Engine) minFuel(p *Pilot, q nlu.Parsed, o *traffic.Track) {
	if o != nil && o.Ground {
		e.say(p, "", "", "roger, say your intentions")
		return
	}
	switch p.Phase {
	case PhInbound, PhPattern, PhCleared:
		p.Overhead, p.Circuits, p.Kind = false, false, "stop"
		if p.Phase == PhCleared {
			e.say(p, "", "", "roger minimum fuel, you are cleared to land runway %s", p.Rwy)
			return
		}
		if o == nil {
			e.say(p, "", "", "roger minimum fuel, no delay expected")
			return
		}
		d := o.Pos.Sub(e.F.Center()).Len()
		n, a, _ := e.sequence(p, p.Rwy, d)
		if a != nil {
			e.say(p, "", "", "roger minimum fuel, number %d behind %s, declare emergency if unable to accept the delay", n, traffic.SpokenType(a.Type))
			return
		}
		e.say(p, "", "", "roger minimum fuel, number 1, no delay expected, continue")
	default:
		e.setArr(p, q)
		p.Phase, p.Via, p.viaAt, p.Kind = PhInbound, "", time.Time{}, "stop"
		dir := ""
		if o != nil {
			v := e.F.Center().Sub(o.Pos)
			dir = "field heading " + e.Mag(v.Hdg()) + ", " + phrase.Miles(v.Len()) + ", "
		}
		e.say(p, "join", p.Rwy, "roger minimum fuel, no delay expected, %srunway %s, %sreport 5 mile final", dir, p.Rwy, e.WindText())
	}
}
