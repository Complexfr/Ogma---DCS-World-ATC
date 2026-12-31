package desk

import (
	"math"
	"slices"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Freqs finds the frequencies, the channels and who listens to them.
type Freqs struct {
	*State

	Presets *PresetBook // aircraft channels, nil if unknown or option off
	Guest   bool        // player on another PC, Shared mode
	Push    pushed
	BadCh   map[float64]bool // channels the pilot reported as wrong
}

// Listeners finds the positions in range that listen to one of the frequencies,
// the active airfield first, then from nearest to farthest.
func (e *Freqs) Listeners(tuned []float64) []phrase.Heard {
	var l []phrase.Heard
	try := func(f *geo.Airfield) {
		for _, svc := range []string{station.Tower, station.Ground, station.Approach} {
			for _, x := range f.Freqs(svc) {
				for _, t := range tuned {
					if math.Abs(x-t) < 0.012 {
						l = append(l, phrase.Heard{F: f, Svc: svc, Zone: nil})
						goto next
					}
				}
			}
		next:
		}
	}
	for _, z := range geo.Zones {
		for _, svc := range []string{station.Civil, station.Military} {
			if z.Map == e.F.Map && slices.ContainsFunc(e.ZoneFreqs(z, svc), func(x float64) bool {
				return slices.ContainsFunc(tuned, func(t float64) bool { return math.Abs(x-t) < 0.012 })
			}) {
				l = append(l, phrase.Heard{F: e.F, Svc: svc, Zone: z})
			}
		}
	}
	if svc := e.SideListener(tuned); svc != "" {
		l = append(l, phrase.Heard{F: e.F, Svc: svc, Zone: nil})
	}
	try(e.F)
	if len(l) > 0 {
		return l
	}
	best, bd := []phrase.Heard(nil), 150*geo.Nm
	for _, f := range geo.Fields {
		if f == e.F.Main() || f.Map != e.F.Map || !e.Called(f) {
			continue
		}
		d := f.Local(e.F.Lat, e.F.Lon).Len()
		if o := e.Tr.Own; o != nil {
			d = f.Local(e.F.Geo(o.Pos)).Len()
			if o.Ground && d > 15*geo.Nm { // on the ground, a distant airfield is only a frequency coincidence
				continue
			}
		}
		if d < bd {
			l = nil
			try(f)
			if len(l) > 0 {
				best, bd = l, d
			}
		}
	}
	return best
}

// SideListener finds the station without an airfield listening on one of the frequencies.
func (e *Freqs) SideListener(tuned []float64) string {
	for _, svc := range append(slices.Clip(station.Sides), station.Guard) {
		for _, x := range e.StationFreqs(svc) {
			if slices.ContainsFunc(tuned, func(t float64) bool { return math.Abs(x-t) < 0.012 }) {
				return svc
			}
		}
	}
	return ""
}

func (e *Freqs) HeardName(h phrase.Heard) string {
	if station.IsSide(h.Svc) {
		return e.SideName(h.Svc)
	}
	if h.Zone != nil {
		return h.Zone.Station(h.Svc)
	}
	return h.F.Name + " " + station.Names[h.Svc]
}
