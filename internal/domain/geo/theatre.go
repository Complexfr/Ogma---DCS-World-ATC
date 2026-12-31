package geo

import (
	"math"
)

// Some DCS maps overlap: Ramat David is on both Syria and Sinai, with different
// frequencies. The position is therefore not enough to know which map we are
// flying on. DCS names it in the loaded mission; failing that, the frequency
// called decides.

// Theatres translates the DCS names (mission.theatre).
var Theatres = map[string]string{
	"Caucasus": "Caucase", "Nevada": "Nevada", "Normandy": "Normandie", "TheChannel": "La Manche", "PersianGulf": "Golfe Persique",
	"Syria": "Syrie", "SinaiMap": "Sinaï", "Iraq": "Irak", "Falklands": "Atlantique Sud", "Kola": "Kola", "Afghanistan": "Afghanistan", "GermanyCW": "Allemagne",
}

// Theatre is the current map. Sure: DCS gave it; otherwise it is inferred.
type Theatre struct {
	Map  string
	Sure bool
}

// With equal positions and no other clue, the Syria map comes before Sinai and
// Iraq, where these airfields are only on the edge.
var mapRank = map[string]int{"Syrie": 1, "Normandie": 1}

const sameSpot = 3 * Nm

// NearestMap finds the nearest airfield on map t. Without it, or if it is far from
// there, all maps count, and stay wins ties.
func NearestMap(lat, lon float64, t, stay string) (*Airfield, float64) {
	find := func(m string) (*Airfield, float64) {
		var best *Airfield
		bd := math.Inf(1)
		for _, f := range Fields {
			if m != "" && f.Map != m || math.Abs(lat-f.Lat) > 4 {
				continue
			}
			if d := f.Local(lat, lon).Sub(f.Center()).Len(); d < bd {
				best, bd = f, d
			}
		}
		return best, bd
	}
	if t != "" {
		if f, d := find(t); d < 200*Nm {
			return f, d
		}
	}
	best, bd := find("")
	if best == nil {
		return Batumi, bd
	}
	if best.Map == stay {
		return best, bd
	}
	if f, d := find(stay); stay != "" && f != nil && d < bd+sameSpot {
		return f, d
	}
	for m := range mapRank {
		if f, d := find(m); mapRank[best.Map] == 0 && f != nil && d < bd+sameSpot {
			return f, d
		}
	}
	return best, bd
}
