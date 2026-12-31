package atc

import (
	"math"
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

func TestZones(t *testing.T) {
	for _, z := range geo.Zones {
		if z.Old {
			continue
		}
		for _, svc := range []string{station.Civil, station.Military} {
			var a *geo.Airfield
			for f, x := range geo.ZoneOf {
				if x == z {
					a = f
				}
			}
			if a == nil {
				t.Fatalf("%s/%s: no airfield", z.Map, z.Name)
			}
			said := z.Station(svc)
			if g, s := nlu.RouteStation(strings.Fields(strings.ToLower(said+" colt")), a); s != svc || len(g) != 1 {
				t.Errorf("%s: %q read as %q, left over %v", z.Map, said, s, g)
			}
			if strings.HasSuffix(model.FreqWords(z.Freqs(svc)[0]), ".") {
				t.Error(z.Station(svc))
			}
			for _, x := range z.Freqs(svc) {
				if k := x / 0.025; math.Abs(k-math.Round(k)) > 1e-6 {
					t.Errorf("%s %s: %.3f off the 25 kHz step", z.Name, svc, x)
				}
				for _, f := range geo.Fields {
					for _, s := range []string{station.Tower, station.Ground, station.Approach} {
						for _, y := range f.Freqs(s) {
							if f.Map == z.Map && math.Abs(x-y) < 0.05 {
								t.Errorf("%s %.3f too close to %s %s", z.Name, x, f.Name, s)
							}
						}
					}
				}
			}
		}
	}
	for f, z := range geo.ZoneOf {
		if z == nil {
			t.Errorf("%s %s without a region", f.Map, f.Name)
		}
	}
	for _, z := range geo.Zones { // all the airfield names exist
		for _, n := range z.Fields {
			if geo.FieldNamed(z.Map, n) == nil {
				t.Errorf("%s: %s unknown", z.Map, n)
			}
		}
	}
}
