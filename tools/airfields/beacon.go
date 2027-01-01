package main

import (
	"strconv"

	"ogma/internal/domain/geo"
)

// beacon is an entry of Beacons.lua.
type beacon struct {
	id, kind, ident, channel string // id: "airfield22_0", or "world_3" away from the airfields
	hz                       float64
	lat, lon, dir            float64 // dir: where a localizer points, opposite to the landing
}

// mhz writes the frequency as in airfields.json.
func (b beacon) mhz() string { return strconv.FormatFloat(b.hz/1e6, 'f', -1, 64) }

// landing is the true heading of the aircraft that follow a localizer.
func (b beacon) landing() float64 { return geo.Norm360(b.dir + 180) }
