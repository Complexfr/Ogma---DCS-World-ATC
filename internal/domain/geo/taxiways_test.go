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
					if c.Strip == s {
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
			// The distance from the start of the route to each runway only grows.
			at, last := 0.0, 0.0
			for _, x := range f.Crossed(r.Path) {
				if at = along(f, x.Strip, r.Path); at < last {
					t.Fatalf("%s %s: runway %s comes too late", c[1], c[2], x.Strip.RwyA)
				}
				last = at
			}
		}
	}
}

// along is the distance travelled when a route first changes side of a runway, measured step by step.
func along(a, s *Airfield, path []Vec) (m float64) {
	first := 0.0
	for i := 1; i < len(path); i++ {
		v := path[i].Sub(path[i-1])
		for k := range 200 {
			_, c := s.Rel(s.RwyA, s.Local(a.Geo(path[i-1].Add(v.Mul(float64(k)/200)))))
			if first == 0 {
				first = c
			}
			if c*first < 0 {
				return m + v.Len()*float64(k)/200
			}
		}
		m += v.Len()
	}
	return m
}

// What is a crossing, and what is not. The axis is that of Batumi; each step is metres along the
// runway, then metres on the right.
func TestCrossedCases(t *testing.T) {
	f := Batumi
	mid := f.Length / 2
	for name, c := range map[string]struct {
		want string
		path [][2]float64
	}{
		"across":                     {"13", [][2]float64{{500, -200}, {500, 200}}},
		"across, the other way":      {"13", [][2]float64{{500, 200}, {500, -200}}},
		"bend on the centreline":     {"13", [][2]float64{{500, 200}, {500, 0}, {500, -200}}},
		"and the other way":          {"13", [][2]float64{{500, -200}, {500, 0}, {500, 200}}},
		"touch from the left":        {"13", [][2]float64{{500, -200}, {500, 0}, {500, -200}}},
		"touch from the right":       {"13", [][2]float64{{500, 200}, {500, 0}, {500, 200}}},
		"along the centreline":       {"", [][2]float64{{100, 0}, {500, 0.4}, {900, -0.4}, {1200, 0}}},
		"along, then the other side": {"13", [][2]float64{{300, -200}, {300, 0}, {2200, 1}, {2200, 200}}},
		"along, then the same side":  {"13", [][2]float64{{300, -200}, {300, 0}, {900, 1}, {900, -200}}},
		"there and back":             {"13 31", [][2]float64{{300, -200}, {300, 200}, {2200, 200}, {2200, -200}}},
		"along, not quite straight":  {"13", [][2]float64{{300, -200}, {300, 3}, {600, -8}, {900, 4}, {900, 200}}},
		"far end":                    {"31", [][2]float64{{mid + 200, -200}, {mid + 200, 200}}},
		"up to the centreline":       {"13", [][2]float64{{300, -200}, {300, 0}}},
		"from the centreline":        {"", [][2]float64{{300, 0}, {300, 200}}},
		"beyond the end":             {"", [][2]float64{{-200, -200}, {-200, 200}}},
		"beyond, then along":         {"", [][2]float64{{-300, -200}, {-100, 200}, {900, 200}}},
		"beside":                     {"", [][2]float64{{500, 200}, {500, 100}}},
		"on it, not to the axis":     {"13", [][2]float64{{500, 200}, {500, 10}, {500, 200}}},
		"in by the end":              {"13", [][2]float64{{-200, 0}, {500, 0}, {500, 200}}},
		"from the runway":            {"", [][2]float64{{500, 8}, {500, -200}}},
	} {
		var path []Vec
		for _, p := range c.path {
			path = append(path, DirVec(f.Course).Mul(p[0]).Add(DirVec(f.Course+90).Mul(p[1])))
		}
		var got []string
		for _, x := range f.Crossed(path) {
			got = append(got, x.End)
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %q, want %q", name, s, c.want)
		}
	}
}
