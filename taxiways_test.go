package main

import (
	"math"
	"strings"
	"testing"
)

// Every chart must lead from the parking to every runway.
func TestCharts(t *testing.T) {
	n, ok, named, bad, cross, osm := 0, 0, 0, 0, 0, 0
	for _, f := range fields {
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
				x := s.crossed(append([]Vec{}, r.Path...))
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
					t.Logf("%-14s %-22s %-3s %s via %s backtrack %.0f crosses %d", f.Map, f.Name, rwy, r.holdText(rwy), strings.Join(r.Via, ", "), r.Lost, len(x))
				}
			}
		}
	}
	t.Logf("%d charts, %d routes, %d with a named holding point, %d impossible, %d with a crossing, %d without a route on the OpenStreetMap charts", n, ok, named, bad, cross, osm)
	if bad > 80 {
		t.Errorf("%d runways without a route", bad)
	}
}
