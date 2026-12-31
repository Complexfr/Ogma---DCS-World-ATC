package geo

// TaxiRoute leads from a position to a holding point or to parking.
type TaxiRoute struct {
	Via  []string // taxiways to follow, without the holding point's own
	Hold string
	Pos  Vec // holding point
	Lost float64
	Path []Vec
	// Loose: holding point known, path unknown (Path goes straight).
	Loose bool
	Legs  []edge // each segment from Path[i] to Path[i+1]
}

// HoldText names the holding point of the route, when a sign names it.
func (r *TaxiRoute) HoldText(rwy string) string {
	if r.Hold == "" {
		return "holding point runway " + rwy
	}
	return "holding point " + r.Hold + ", runway " + rwy
}
