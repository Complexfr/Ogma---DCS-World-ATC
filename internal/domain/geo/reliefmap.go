package geo

import (
	"math"
)

type ReliefMap struct {
	lat, lon float64
	w, h     int
	cell     []byte
}

// View gives the whole relief to a page: the south-west corner, the size, the step in degrees,
// and the cells, each in steps of the given height in feet.
func (r *ReliefMap) View() map[string]any {
	return map[string]any{"lat": r.lat, "lon": r.lon, "w": r.w, "h": r.h, "step": ReliefStep, "unit": reliefUnit / Ft, "cells": r.cell}
}

// At returns the highest point of the cell, in feet.
func (r *ReliefMap) At(lat, lon float64) (float64, bool) {
	i, j := int(math.Floor((lat-r.lat)/ReliefStep)), int(math.Floor((lon-r.lon)/ReliefStep))
	if i < 0 || j < 0 || i >= r.h || j >= r.w {
		return 0, false
	}
	return float64(r.cell[i*r.w+j]) * reliefUnit / Ft, true
}
