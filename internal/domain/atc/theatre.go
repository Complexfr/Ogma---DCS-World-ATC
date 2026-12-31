package atc

import (
	"log"
	"math"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// at gives the position of the player, or that of the airfield.
func (e *Engine) at() (lat, lon float64) {
	if o := e.Tr.Own; o != nil {
		return e.F.Geo(o.Pos)
	}
	return e.F.Lat, e.F.Lon
}

func (e *Engine) busy() bool {
	for _, p := range e.Pilots {
		if p.Contacted && p.Phase != PhLeft && p.Phase != PhEnroute && !(p.Phase == PhNew && !p.Greeted) {
			return true
		}
	}
	return false
}

// Elsewhere looks, at the same spot on another map, for an airfield with a
// position listening on one of the frequencies.
func (e *Engine) Elsewhere(tuned []float64) *geo.Airfield {
	lat, lon := e.at()
	seen := map[string]bool{e.F.Map: true}
	for _, g := range geo.Fields {
		if seen[g.Map] {
			continue
		}
		seen[g.Map] = true
		f, d := geo.NearestMap(lat, lon, g.Map, "")
		if f.Map != g.Map || d > 80*geo.Nm {
			continue
		}
		for _, svc := range []string{station.Tower, station.Ground, station.Approach} {
			for _, x := range f.Freqs(svc) {
				for _, t := range tuned {
					if math.Abs(x-t) < 0.012 {
						return f
					}
				}
			}
		}
	}
	return nil
}

// Remap changes map when nobody here is listening on the frequency called and it
// belongs to the same spot on another map.
func (e *Engine) Remap(tuned []float64) bool {
	if e.Theatre.Sure || len(tuned) == 0 || e.busy() || len(e.Listeners(tuned)) > 0 {
		return false
	}
	f := e.Elsewhere(tuned)
	if f == nil {
		return false
	}
	log.Printf("map: %s instead of %s, from frequency %s", f.Map, e.F.Map, station.Mhz(tuned))
	e.Theatre = geo.Theatre{Map: f.Map}
	e.SetField(f)
	return true
}

// Deaf explains why nobody hears.
func (e *Engine) Deaf(tuned []float64) string {
	return "aucune station sur " + station.Mhz(tuned)
}
