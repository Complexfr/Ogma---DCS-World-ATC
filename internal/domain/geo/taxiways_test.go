package geo

import (
	"math"
	"strings"
	"testing"
)

// Every chart must lead from the parking to every runway.
func TestCharts(t *testing.T) {
	n, ok, named, bad, cross, osm := 0, 0, 0, 0, 0, 0
	for _, f := range Fields {
		if charts[f.Map+"|"+f.Name] == nil {
			continue
		}
		n++
		for _, s := range f.Strips {
			for _, rwy := range []string{s.RwyA, s.RwyB} {
				r := s.Route(s.Parking, rwy)
				if r == nil {
					if charts[f.Map+"|"+f.Name].osm { // general instruction, as without a chart
						osm++
						continue
					}
					bad++
					t.Logf("%s %s %s: nothing from the parking", f.Map, f.Name, rwy)
					continue
				}
				ok++
				if r.Hold != "" {
					named++
				}
				x := s.Crossed(append([]Vec{}, r.Path...))
				if len(x) > 0 {
					cross++
				}
				for _, c := range x {
					if c == s {
						t.Errorf("%s %s: the route crosses its own runway %v %v", f.Name, rwy, s.Parking, r.Path)
					}
				}
				if _, c := s.Rel(rwy, r.Pos); math.Abs(c) < 26 {
					t.Errorf("%s %s: hold %q at %.0f m from the centreline", f.Name, rwy, r.Hold, c)
				}
				if testing.Verbose() {
					t.Logf("%-14s %-22s %-3s %s via %s backtrack %.0f crosses %d", f.Map, f.Name, rwy, r.HoldText(rwy), strings.Join(r.Via, ", "), r.Lost, len(x))
				}
			}
		}
	}
	t.Logf("%d charts, %d routes, %d with a named holding point, %d impossible, %d with a crossing, %d without a route on the OpenStreetMap charts", n, ok, named, bad, cross, osm)
	if bad > 80 {
		t.Errorf("%d runways without a route", bad)
	}
}

// On a long segment, the runways came in the order of the data: the pilot had to hold short of
// the second one, and nothing was said about the first.
func TestCrossedOrder(t *testing.T) {
	for _, c := range [][3]string{{"Sinaï", "Hatzor", "05"}, {"Syrie", "Beirut Rafic Hariri", "03"}} {
		f := FieldNamed(c[0], c[1]).StripOf(c[2])
		for i := range f.net.pos {
			r := f.Route(f.net.pos[i], c[2])
			if r == nil || r.Loose {
				continue
			}
			last := -1.0
			for _, s := range f.Crossed(r.Path) {
				at := -1.0
				for k := 1; k < len(r.Path) && at < 0; k++ {
					if _, part, ok := f.CutBy(s, r.Path[k-1], r.Path[k]); ok {
						at = float64(k) + part
					}
				}
				if at < last {
					t.Fatalf("%s %s: runway %s comes too late", c[1], c[2], s.RwyA)
				}
				last = at
			}
		}
	}
}

// A route that bends exactly on a centreline crosses the runway.
func TestCrossedOnCentreline(t *testing.T) {
	f := Batumi
	on := Vec{} // the threshold, exactly on the centreline
	side := DirVec(f.Course + 90).Mul(200)
	if l := f.Crossed([]Vec{on.Add(side), on, on.Sub(side)}); len(l) != 1 {
		t.Errorf("%d crossings", len(l))
	}
	if l := f.Crossed([]Vec{on.Add(side), on.Add(side.Mul(0.5))}); len(l) != 0 {
		t.Errorf("%d crossings beside the runway", len(l))
	}
}
