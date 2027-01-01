package tower

import (
	"fmt"
	"math"

	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Diverts sends the pilot to another airfield.
type Diverts struct {
	*desk.Desk
}

// Divert picks the nearest airfield with a runway long enough for a fighter. not
// is the airfield to avoid.
func (e *Diverts) Divert(o *traffic.Track, not *geo.Airfield) (*geo.Airfield, float64) {
	var best *geo.Airfield
	bd := math.Inf(1)
	for _, long := range []bool{true, false} {
		for _, f := range geo.Fields {
			if f.Map != e.F.Map || f == not || long && f.Length < config.Runway.Long && !aircraft.Of(o.Type).Helicopter {
				continue
			}
			if d := e.FieldPos(f).Sub(o.Pos).Len(); d < bd {
				best, bd = f, d
			}
		}
		if best != nil {
			return best, bd
		}
	}
	return e.F, e.F.Center().Sub(o.Pos).Len()
}

func (e *Diverts) DivertText(f *geo.Airfield, o *traffic.Track) string {
	v := e.FieldPos(f).Sub(o.Pos)
	return fmt.Sprintf("nearest suitable airfield %s, heading %s, %s, runway %s %s, %d feet long, contact %s Approach on %s",
		f.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()), f.RwyA, f.RwyB, phrase.Round(f.Length/geo.Ft, 100), f.Name, station.Mhz(f.Freqs(station.Approach)[:1]))
}
