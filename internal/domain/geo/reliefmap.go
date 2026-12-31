package geo

import (
	"math"
)

type ReliefMap struct {
	lat, lon float64
	w, h     int
	cell     []byte
}

// At returns the highest point of the cell, in feet.
func (r *ReliefMap) At(lat, lon float64) (float64, bool) {
	i, j := int(math.Floor((lat-r.lat)/ReliefStep)), int(math.Floor((lon-r.lon)/ReliefStep))
	if i < 0 || j < 0 || i >= r.h || j >= r.w {
		return 0, false
	}
	return float64(r.cell[i*r.w+j]) * reliefUnit / Ft, true
}
