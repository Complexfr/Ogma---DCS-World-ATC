package geo

import (
	"math"
	"testing"

	"ogma/internal/domain/station"
)

// Every country has one self-announce frequency, that no station of its map uses.
func TestSelfAnnounce(t *testing.T) {
	for _, z := range Zones {
		if len(z.FreqA) != 1 {
			t.Fatal(z.Map, z.Name, z.FreqA)
		}
		x := z.FreqA[0]
		if z.Old != (x < 150) || station.NearGuard(x, 0.1) || math.Abs(x/0.025-math.Round(x/0.025)) > 1e-6 {
			t.Error(z.Map, z.Name, x)
		}
		if SelfAnnounce(z.Map, z.FreqA) != z {
			t.Error(z.Map, z.Name, "shares its frequency")
		}
		var l []float64
		for _, o := range Zones {
			if o.Map == z.Map {
				l = append(append(append(l, o.FreqC...), o.FreqM...), o.FreqI...)
			}
		}
		for _, v := range SideFreqs[z.Map] {
			l = append(l, v...)
		}
		for _, f := range Fields {
			if f.Map == z.Map {
				l = append(append(append(append(l, f.Freqs(station.Tower)...), f.Freqs(station.Ground)...), f.Freqs(station.Approach)...), f.AtisFreqs()...)
			}
		}
		for _, v := range l {
			if math.Abs(v-x) < 0.05 {
				t.Errorf("%s %s: %.3f too close to %.3f", z.Map, z.Name, x, v)
			}
		}
	}
}
