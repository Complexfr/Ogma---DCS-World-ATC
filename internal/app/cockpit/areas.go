// Package cockpit reads the mission and the aircraft: zones, weather, channels, airfield followed and AI wingmen.
package cockpit

import (
	"math"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
)

// Areas applies the zones drawn in the mission.
type Areas struct {
	*core.Base

	areas    map[int]dcs.ExportMsg // mission zones, by number
	areaEnd  bool                  // full list received
	areaAt   time.Time
	areaSaid string
}

func OnGlobe(lat, lon float64) bool {
	return math.Abs(lat) <= 90 && math.Abs(lon) <= 180 && lat == lat && lon == lon
}
