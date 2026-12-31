package geo

import (
	"testing"

	"ogma/internal/domain/station"
)

func TestSideFreqs(t *testing.T) {
	for m, l := range SideFreqs {
		for svc, fr := range l {
			for _, x := range fr {
				n := 0
				for _, y := range takenFreqs[m] {
					if y > x-0.05 && y < x+0.05 {
						n++
					}
				}
				if svc == station.Guard {
					n++ // reserved: no other station on it
				}
				if n != 1 {
					t.Errorf("%s %s %.3f taken %d times", m, svc, x, n)
				}
			}
		}
	}
}
