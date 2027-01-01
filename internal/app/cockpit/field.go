package cockpit

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// Field follows the airfield in use and the one being looked at.
type Field struct {
	*core.Base

	look   lookState
	Called bool // airfield chosen over the radio, takes priority over the setting
	Shown  *geo.Airfield
}

// Airfield whose frequencies are being looked up, in the Ogma window and in the
// DCS one. ATC itself always follows the aircraft.

const (
	LookDep  = "@depart"
	LookNear = "@proche"
)

type lookState struct {
	dep, near *geo.Airfield
	at        time.Time
}

// LookTick keeps the departure airfield, the last one where the aircraft was on
// the ground, and the nearest one (lock held).
func (a *Field) LookTick(now time.Time) {
	s, o := &a.look, a.E.Tr.Own
	if o == nil || now.Sub(s.at) < config.Dcs.FieldEvery {
		return
	}
	s.at = now
	lat, lon := a.E.F.Geo(o.Pos)
	f, d := geo.NearestMap(lat, lon, a.E.Theatre.Map, a.E.F.Map)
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
func (a *Field) depField() *geo.Airfield {
	if a.look.dep != nil {
		return a.look.dep
	}
	if f := a.E.Plans.FiledPlan(); f != nil {
		return geo.FieldNamed(f.Plan.Map, f.Plan.Dep)
	}
	return nil
}

// LookF is the airfield being looked up (lock held).
func (a *Field) LookF() *geo.Airfield {
	f := a.E.F.Main()
	var x *geo.Airfield
	switch a.Cfg.Look {
	case "":
	case LookDep:
		x = a.depField()
	case LookNear:
		x = a.look.near
	default:
		m, n, _ := strings.Cut(a.Cfg.Look, "|")
		x = geo.FieldNamed(m, n)
	}
	if x != nil {
		f = x.Main()
	}
	return f
}

// LookView gives the interface the airfield being looked up and those of the automatic choices.
func (a *Field) LookView() map[string]string {
	name := func(f *geo.Airfield) string {
		if f == nil {
			return ""
		}
		return f.Name
	}
	id := ""
	if f := a.LookF(); f != a.E.F.Main() {
		id = f.Map + "|" + f.Name
	}
	return map[string]string{"id": id, "sel": a.Cfg.Look, "dep": name(a.depField()), "near": name(a.look.near)}
}

// LookName is the header of the frequencies in the DCS window.
func (a *Field) LookName() string {
	n := a.LookF().Name
	switch {
	case a.Cfg.Look == LookDep && a.depField() != nil:
		return a.SubTr("Départ") + " · " + n
	case a.Cfg.Look == LookNear && a.look.near != nil:
		return a.SubTr("Le plus proche") + " · " + n
	}
	return n
}

// FieldChanged announces a change of airfield (lock held).
func (a *Field) FieldChanged() {
	f := a.E.F
	if f == a.Shown {
		return
	}
	a.Shown = f
	if a.Cfg.Runway != f.RwyA && a.Cfg.Runway != f.RwyB {
		a.Cfg.Runway = ""
	}
	a.E.Force = a.Cfg.Runway
	if a.Rec != nil {
		a.Rec.Expect(a.E.Words())
	}
	a.Add("info", fmt.Sprintf("Terrain : %s (%s). Sol %s, tour %s, approche %s.%s", f.Name, f.Map, f.FreqText(station.Ground), f.FreqText(station.Tower), f.FreqText(station.Approach), geo.RouteInfo(f)), "")
}

// Remap does the same for the player on this PC, unless the airfield was chosen by
// hand (lock held).
func (a *Field) Remap(tuned []float64) {
	if a.Cfg.Source == "dcs" && a.Cfg.Field == "" && a.E.Remap(tuned) {
		a.FieldChanged()
	}
}

// DeafHelp adds what Ogma is set to, and what to do (lock held).
func (a *Field) DeafHelp(tuned []float64) string {
	f := a.E.F
	if geo.SelfAnnounce(f.Map, tuned) != nil {
		return ""
	}
	s := fmt.Sprintf(". Ici %s, carte %s : Sol %s, Tour %s", f.Name, f.Map, f.FreqText(station.Ground), f.FreqText(station.Tower))
	if g := a.E.Elsewhere(tuned); g != nil && a.Cfg.Field != "" {
		s += fmt.Sprintf(". C'est la fréquence de %s sur la carte %s : remets le terrain sur Automatique", g.Name, g.Map)
	}
	return s
}

// OnTheatre receives the map of the loaded mission, empty if it is unreadable
// (lock held).
func (a *Field) OnTheatre(name string) {
	name = strings.TrimSpace(name)
	m := geo.MapOf(name)
	if m == "" {
		a.E.Theatre.Sure = false
		return
	}
	if t := (geo.Theatre{Map: m, Sure: true}); a.E.Theatre != t {
		log.Printf("map: %s, from DCS", m)
		a.E.Theatre = t
	}
	if c, _, ok := strings.Cut(a.Cfg.Field, "|"); ok && c != m && a.Cfg.Source == "dcs" {
		a.Add("info", "Le terrain choisi est sur la carte "+c+", mais tu voles sur "+m+". Ogma repasse en automatique.", "")
		a.Cfg.Field, a.Cfg.Runway, a.Called = "", "", false
		a.Save()
	}
}
