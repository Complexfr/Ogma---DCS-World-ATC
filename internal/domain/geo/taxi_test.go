package geo

import (
	"math"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	for _, f := range Fields {
		if f.Map != "Caucase" {
			continue
		}
		if f.net == nil {
			t.Errorf("%s: no taxiway", f.Name)
			continue
		}
		for _, w := range f.Ways {
			for _, p := range w.Pts {
				for _, rwy := range []string{f.RwyA, f.RwyB} {
					_, c := f.Rel(rwy, p)
					if math.Abs(c) < 120 {
						continue
					}
					r := f.Route(p, rwy)
					if r == nil {
						t.Errorf("%s %s: no path from %s", f.Name, rwy, w.Name)
						continue
					}
					if r.Hold == "" {
						t.Errorf("%s %s: unnamed holding point from %s", f.Name, rwy, w.Name)
					}
					if _, c := f.Rel(rwy, r.Pos); math.Abs(c) < 45 {
						t.Errorf("%s %s: hold %s at %.0f m from the centreline", f.Name, rwy, r.Hold, c)
					}
				}
			}
		}
		for _, rwy := range []string{f.RwyA, f.RwyB} {
			if r := f.Route(f.Parking, rwy); r != nil {
				t.Logf("%-22s %-3s hold %-10s via %-30s backtrack %.0f m", f.Name, rwy, r.Hold, strings.Join(r.Via, ", "), r.Lost)
			} else {
				t.Logf("%-22s %-3s nothing from the default apron", f.Name, rwy)
			}
		}
	}
}
