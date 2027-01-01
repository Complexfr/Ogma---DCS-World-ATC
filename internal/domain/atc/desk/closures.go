package desk

import (
	"fmt"
	"math"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
)

// Closures knows which runways are closed, and why.
type Closures struct {
	*State
}

// Closed runway: a bomb hit it, a wreck or a vehicle is on it, or the player
// closed it in the window for practice. DCS says nothing about runway condition:
// Ogma infers it from what it sees.

const (
	shutBomb = "damage"
)

func (e *Closures) Shut(f *geo.Airfield) *Closure {
	if e.Air == nil {
		return nil
	}
	return e.Air.Shut[f]
}

func (e *Closures) CloseRwy(f *geo.Airfield, c Closure) {
	if e.Air.Shut == nil {
		e.Air.Shut = map[*geo.Airfield]*Closure{}
	}
	if old := e.Air.Shut[f]; old != nil && (old.Manual && !c.Manual || old.Why == c.Why && c.Until.IsZero()) {
		old.Seen = c.Seen
		return
	}
	e.Air.Shut[f] = &c
}

// Bombed closes the runway hit by a bomb. pos is in f's frame.
func (e *Closures) Bombed(pos geo.Vec, f *geo.Airfield) bool {
	hit := false
	lat, lon := f.Geo(pos)
	for _, x := range geo.Fields {
		if x.Map != f.Map || math.Abs(x.Lat-lat) > 0.1 || math.Abs(x.Lon-lon) > 0.15 {
			continue
		}
		for _, s := range x.Strips {
			d, c := s.Rel(s.RwyA, s.Local(lat, lon))
			if -d > -10 && -d < s.Length+10 && math.Abs(c) < max(s.Half, 20)+8 {
				e.CloseRwy(s, Closure{Why: shutBomb, Until: e.Now().Add(config.Runway.RepairTime)})
				hit = true
			}
		}
	}
	return hit
}

// ToggleRwy closes or reopens the runway from the window.
func (e *Closures) ToggleRwy() {
	if e.Shut(e.F) != nil {
		delete(e.Air.Shut, e.F)
		return
	}
	e.CloseRwy(e.F, Closure{Why: model.ShutWork, Until: e.Now().Add(config.Runway.RepairTime), Manual: true})
}

func (e *Closures) closedAtis() string {
	s := ""
	for _, x := range e.F.Strips {
		if c := e.Shut(x); c != nil {
			s += ". Runway " + x.RwyA + " " + x.RwyB + " closed"
		}
	}
	return s
}

var shutFrench = map[string]string{shutBomb: "touchée par une bombe", model.ShutWreck: "avion immobilisé", model.ShutCar: "véhicule sur la piste", model.ShutWork: "travaux", model.ShutMayday: "avion en détresse", model.ShutTrash: "débris sur la piste"}

func (e *Closures) ShutView() string {
	c := e.Shut(e.F)
	if c == nil {
		return ""
	}
	s := "Piste " + e.F.RwyA + "/" + e.F.RwyB + " fermée : " + shutFrench[c.Why]
	if !c.Until.IsZero() {
		s += fmt.Sprintf(", encore %d min", int(math.Ceil(c.Until.Sub(e.Now()).Minutes())))
	}
	if e.Air.Sur.Strip == e.F && e.Air.Sur.Why == c.Why {
		s += ". Imprévu d'Ogma"
	}
	return s + "."
}
