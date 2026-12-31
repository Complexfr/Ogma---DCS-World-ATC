package geo

import (
	"testing"

	"ogma/internal/domain/station"
)

func TestAtisFreqs(t *testing.T) {
	for _, f := range Fields {
		for _, x := range f.AtisFreqs() {
			for _, svc := range []string{station.Tower, station.Ground, station.Approach} {
				for _, y := range f.Freqs(svc) {
					if x-y < 0.05 && y-x < 0.05 {
						t.Errorf("%s: ATIS %.3f = %s", f.Name, x, svc)
					}
				}
			}
		}
	}
}
