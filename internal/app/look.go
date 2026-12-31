package app

import (
	"math"
	"strings"
	"time"

	"ogma/internal/domain/geo"
)

// Airfield whose frequencies are being looked up, in the Ogma window and in the
// DCS one. ATC itself always follows the aircraft.

const (
	lookDep  = "@depart"
	lookNear = "@proche"
)

type lookState struct {
	dep, near *geo.Airfield
	at        time.Time
}

// lookTick keeps the departure airfield, the last one where the aircraft was on
// the ground, and the nearest one (lock held).
func (a *App) lookTick(now time.Time) {
	s, o := &a.look, a.e.Tr.Own
	if o == nil || now.Sub(s.at) < time.Second {
		return
	}
	s.at = now
	lat, lon := a.e.F.Geo(o.Pos)
	f, d := geo.NearestMap(lat, lon, a.e.Theatre.Map, a.e.F.Map)
	if f == nil || math.IsInf(d, 1) {
		return
	}
	s.near = f
	if s.dep != nil && s.dep.Map != f.Map { // another mission
		s.dep = nil
	}
	if o.Ground && d < 5000 {
		s.dep = f
	}
}

// depField is the departure airfield: the one the aircraft left, or else the one
// in the filed flight plan.
func (a *App) depField() *geo.Airfield {
	if a.look.dep != nil {
		return a.look.dep
	}
	if f := a.e.Plans.FiledPlan(); f != nil {
		return geo.FieldNamed(f.Plan.Map, f.Plan.Dep)
	}
	return nil
}

// lookF is the airfield being looked up (lock held).
func (a *App) lookF() *geo.Airfield {
	f := a.e.F.Main()
	var x *geo.Airfield
	switch a.cfg.Look {
	case "":
	case lookDep:
		x = a.depField()
	case lookNear:
		x = a.look.near
	default:
		m, n, _ := strings.Cut(a.cfg.Look, "|")
		x = geo.FieldNamed(m, n)
	}
	if x != nil {
		f = x.Main()
	}
	return f
}

// lookView gives the interface the airfield being looked up and those of the automatic choices.
func (a *App) lookView() map[string]string {
	name := func(f *geo.Airfield) string {
		if f == nil {
			return ""
		}
		return f.Name
	}
	id := ""
	if f := a.lookF(); f != a.e.F.Main() {
		id = f.Map + "|" + f.Name
	}
	return map[string]string{"id": id, "sel": a.cfg.Look, "dep": name(a.depField()), "near": name(a.look.near)}
}

// lookName is the header of the frequencies in the DCS window.
func (a *App) lookName() string {
	n := a.lookF().Name
	switch {
	case a.cfg.Look == lookDep && a.depField() != nil:
		return a.subTr("Départ") + " · " + n
	case a.cfg.Look == lookNear && a.look.near != nil:
		return a.subTr("Le plus proche") + " · " + n
	}
	return n
}
