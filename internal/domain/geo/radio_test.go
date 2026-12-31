package geo

import (
	"testing"

	"ogma/internal/domain/station"
)

func TestServiceFrequencies(t *testing.T) {
	for _, f := range Fields {
		for _, svc := range []string{station.Ground, station.Tower, station.Approach} {
			for _, x := range f.Freqs(svc) {
				if x == 121.5 || x == 243 {
					t.Error(f.Name, svc, "on a distress frequency")
				}
			}
		}
	}
	if Batumi.FreqText(station.Tower) != "131.0" || Batumi.FreqText(station.Ground) != "131.2" || Batumi.FreqText(station.Approach) != "131.4" {
		t.Error("Batumi frequencies")
	}
}
