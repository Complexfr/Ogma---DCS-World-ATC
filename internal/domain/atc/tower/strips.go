package tower

import (
	"math"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Strips changes runway, or handles one that closes.
type Strips struct {
	*desk.Desk
	Runway  *Runway
	Ground  *Ground
	Diverts *Diverts
}

// Airfields with several runways: Ogma uses only one at a time, chosen by the
// pilot, the setting or the wind.

// SetStrip changes runway without touching the contacts in progress.
func (e *Strips) SetStrip(f *geo.Airfield) {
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
		e.Cas.Pos = f.Local(old.Geo(e.Cas.Pos))
	}
	e.LastPos = f.Local(old.Geo(e.LastPos))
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

// PickStrip picks the runway from the wind as long as no operation is in progress:
// the main one, unless its crosswind exceeds 10 knots.
func (e *Strips) PickStrip() {
	if len(e.F.Strips) < 2 || e.Force != "" {
		return
	}
	for _, p := range e.Pilots {
		if p.Rwy != "" && p.Phase != model.PhLeft && p.Phase != model.PhEnroute {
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

// WrongStrip reports a line-up with a runway other than the cleared one.
func (e *Strips) WrongStrip(p *model.Pilot, o *traffic.Track, quiet bool) bool {
	if len(e.F.Strips) < 2 || !quiet || o.Ground {
		return false
	}
	s, r := e.Runway.lined(o)
	if s == nil || s == e.F || p.Rwy == "" {
		p.WrongAt = time.Time{}
		return false
	}
	if p.WrongAt.IsZero() { // it may just be crossing this centreline to join its own
		p.WrongAt = e.Now()
	}
	if _, c := e.F.Rel(p.Rwy, o.Pos); math.Abs(c) < 130 || e.Now().Sub(p.WrongAt) < config.Runway.WrongEvery || !e.Once(p, "strip", 40e9) {
		return false
	}
	e.Say(p, "", "", "you are lined up with runway %s, your runway is %s, correct or request runway %s", r, p.Rwy, r)
	return true
}
