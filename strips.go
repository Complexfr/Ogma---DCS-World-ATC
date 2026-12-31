package main

import (
	"math"
	"time"
)

// Airfields with several runways: Ogma uses only one at a time, chosen by the
// pilot, the setting or the wind.

func (a *Airfield) runwayNames() (l []string) {
	for _, s := range a.Strips {
		l = append(l, s.RwyA, s.RwyB)
	}
	return
}

// setStrip changes runway without touching the contacts in progress.
func (e *Engine) setStrip(f *Airfield) {
	old := e.F
	if f == nil || f == old || f.main() != old.main() {
		return
	}
	conv := func(t *Track) {
		if t == nil {
			return
		}
		t.Pos = f.Local(old.Geo(t.Pos))
		for i := range t.hist {
			t.hist[i].p = f.Local(old.Geo(t.hist[i].p))
		}
	}
	conv(e.Tr.Own)
	for _, l := range []map[string]*Track{e.Tr.Others, e.Tr.Ships} {
		for _, t := range l {
			conv(t)
		}
	}
	if e.cas != nil {
		e.cas.pos = f.Local(old.Geo(e.cas.pos))
	}
	e.lastPos = f.Local(old.Geo(e.lastPos))
	for _, p := range e.Pilots {
		if p.stand != nil {
			v := f.Local(old.Geo(*p.stand))
			p.stand = &v
		}
		p.hold, p.cross = nil, nil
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
		if p.Rwy != "" && p.Phase != phLeft && p.Phase != phEnroute {
			return
		}
	}
	best := e.F.Strips[0]
	if e.shut(best) != nil {
		if e.shut(e.F) == nil {
			return
		}
		if s := e.openStrip(); s != nil {
			e.setStrip(s)
		}
		return
	}
	if e.WindOK {
		cross := func(f *Airfield) float64 {
			return e.WindKt * math.Abs(math.Sin((e.WindDir+f.MagVar-f.Course)*rad))
		}
		if cross(best) > 10 {
			for _, s := range e.F.Strips[1:] {
				if s.Length > 1500 && e.shut(s) == nil && cross(s) < cross(best)-5 {
					best = s
				}
			}
		}
	}
	e.setStrip(best)
}

// crossTraffic: an aircraft is rolling or landing on a runway that crosses yours.
func (e *Engine) crossTraffic(p *Pilot) string {
	for _, s := range e.F.Strips {
		if s == e.F || !e.F.crosses(s) {
			continue
		}
		for _, t := range e.others(p) {
			x := *t // in the other runway's frame
			x.Pos = s.Local(e.F.Geo(t.Pos))
			if x.onRunway(s) && x.GS > 30 {
				return spokenType(t.Type) + " on crossing runway"
			}
			for _, r := range []string{s.RwyA, s.RwyB} {
				if l, d := x.Leg(s, r); l == "final" && x.eta(d) < 60 {
					return spokenType(t.Type) + " landing on crossing runway " + r
				}
			}
		}
	}
	return ""
}

// lined returns the runway of the airfield you are actually lined up with.
func (e *Engine) lined(o *Track) (*Airfield, string) {
	var bs *Airfield
	br, bc := "", 90.0
	for _, s := range e.F.Strips {
		x := *o
		x.Pos = s.Local(e.F.Geo(o.Pos))
		for _, r := range []string{s.RwyA, s.RwyB} {
			if l, d := x.Leg(s, r); l == "final" && d > 0.7*nm && d < 3*nm && math.Abs(angDiff(o.Trk, s.RwyHdg(r))) < 8 {
				if _, c := s.Rel(r, x.Pos); math.Abs(c) < bc {
					bs, br, bc = s, r, math.Abs(c)
				}
			}
		}
	}
	return bs, br
}

// wrongStrip reports a line-up with a runway other than the cleared one.
func (e *Engine) wrongStrip(p *Pilot, o *Track, quiet bool) bool {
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
	if _, c := e.F.Rel(p.Rwy, o.Pos); math.Abs(c) < 130 || e.Now().Sub(p.wrongAt) < 9*time.Second || !e.once(p, "strip", 40e9) {
		return false
	}
	e.say(p, "", "", "you are lined up with runway %s, your runway is %s, correct or request runway %s", r, p.Rwy, r)
	return true
}
