package atc

import (
	"math"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Airfields with several runways: Ogma uses only one at a time, chosen by the
// pilot, the setting or the wind.

// SetStrip changes runway without touching the contacts in progress.
func (e *Engine) SetStrip(f *geo.Airfield) {
	old := e.F
	if f == nil || f == old || f.Main() != old.Main() {
		return
	}
	conv := func(t *traffic.Track) {
		if t == nil {
			return
		}
		t.Pos = f.Local(old.Geo(t.Pos))
		for i := range t.Hist {
			t.Hist[i].P = f.Local(old.Geo(t.Hist[i].P))
		}
	}
	conv(e.Tr.Own)
	for _, l := range []map[string]*traffic.Track{e.Tr.Others, e.Tr.Ships} {
		for _, t := range l {
			conv(t)
		}
	}
	if e.Cas != nil {
		e.Cas.pos = f.Local(old.Geo(e.Cas.pos))
	}
	e.lastPos = f.Local(old.Geo(e.lastPos))
	for _, p := range e.Pilots {
		if p.Stand != nil {
			v := f.Local(old.Geo(*p.Stand))
			p.Stand = &v
		}
		p.Hold, p.Cross = nil, nil
		if p.Rwy != "" && f.Runway(p.Rwy) == "" { // the pilot's runway no longer exists here
			p.Rwy, p.Vector = "", false
		}
	}
	if e.Force != "" && f.Runway(e.Force) == "" {
		e.Force = ""
	}
	e.F, e.Tr.F = f, f
}

// pickStrip picks the runway from the wind as long as no operation is in progress:
// the main one, unless its crosswind exceeds 10 knots.
func (e *Engine) pickStrip() {
	if len(e.F.Strips) < 2 || e.Force != "" {
		return
	}
	for _, p := range e.Pilots {
		if p.Rwy != "" && p.Phase != PhLeft && p.Phase != PhEnroute {
			return
		}
	}
	best := e.F.Strips[0]
	if e.Shut(best) != nil {
		if e.Shut(e.F) == nil {
			return
		}
		if s := e.openStrip(); s != nil {
			e.SetStrip(s)
		}
		return
	}
	if e.WindOK {
		cross := func(f *geo.Airfield) float64 {
			return e.WindKt * math.Abs(math.Sin((e.WindDir+f.MagVar-f.Course)*geo.Rad))
		}
		if cross(best) > 10 {
			for _, s := range e.F.Strips[1:] {
				if s.Length > 1500 && e.Shut(s) == nil && cross(s) < cross(best)-5 {
					best = s
				}
			}
		}
	}
	e.SetStrip(best)
}

// crossTraffic: an aircraft is rolling or landing on a runway that crosses yours.
func (e *Engine) crossTraffic(p *Pilot) string {
	for _, s := range e.F.Strips {
		if s == e.F || !e.F.Crosses(s) {
			continue
		}
		for _, t := range e.Others(p) {
			x := *t // in the other runway's frame
			x.Pos = s.Local(e.F.Geo(t.Pos))
			if x.OnRunway(s) && x.GS > 30 {
				return traffic.SpokenType(t.Type) + " on crossing runway"
			}
			for _, r := range []string{s.RwyA, s.RwyB} {
				if l, d := x.Leg(s, r); l == "final" && x.Eta(d) < 60 {
					return traffic.SpokenType(t.Type) + " landing on crossing runway " + r
				}
			}
		}
	}
	return ""
}

// lined returns the runway of the airfield you are actually lined up with.
func (e *Engine) lined(o *traffic.Track) (*geo.Airfield, string) {
	var bs *geo.Airfield
	br, bc := "", 90.0
	for _, s := range e.F.Strips {
		x := *o
		x.Pos = s.Local(e.F.Geo(o.Pos))
		for _, r := range []string{s.RwyA, s.RwyB} {
			if l, d := x.Leg(s, r); l == "final" && d > 0.7*geo.Nm && d < 3*geo.Nm && math.Abs(geo.AngDiff(o.Trk, s.RwyHdg(r))) < 8 {
				if _, c := s.Rel(r, x.Pos); math.Abs(c) < bc {
					bs, br, bc = s, r, math.Abs(c)
				}
			}
		}
	}
	return bs, br
}

// wrongStrip reports a line-up with a runway other than the cleared one.
func (e *Engine) wrongStrip(p *Pilot, o *traffic.Track, quiet bool) bool {
	if len(e.F.Strips) < 2 || !quiet || o.Ground {
		return false
	}
	s, r := e.lined(o)
	if s == nil || s == e.F || p.Rwy == "" {
		p.wrongAt = time.Time{}
		return false
	}
	if p.wrongAt.IsZero() { // it may just be crossing this centreline to join its own
		p.wrongAt = e.Now()
	}
	if _, c := e.F.Rel(p.Rwy, o.Pos); math.Abs(c) < 130 || e.Now().Sub(p.wrongAt) < 9*time.Second || !e.Once(p, "strip", 40e9) {
		return false
	}
	e.say(p, "", "", "you are lined up with runway %s, your runway is %s, correct or request runway %s", r, p.Rwy, r)
	return true
}
