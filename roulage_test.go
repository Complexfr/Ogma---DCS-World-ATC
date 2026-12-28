package main

import (
	"math"
	"strings"
	"testing"
)

// Chaque plan doit mener du parking à chaque piste.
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
					if charts[f.Map+"|"+f.Name].osm { // consigne générale, comme sans plan
						osm++
						continue
					}
					bad++
					t.Logf("%s %s %s : rien depuis le parking", f.Map, f.Name, rwy)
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
						t.Errorf("%s %s : l'itinéraire traverse sa propre piste %v %v", f.Name, rwy, s.Parking, r.Path)
					}
				}
				if _, c := s.Rel(rwy, r.Pos); math.Abs(c) < 26 {
					t.Errorf("%s %s : arrêt %q à %.0f m de l'axe", f.Name, rwy, r.Hold, c)
				}
				if testing.Verbose() {
					t.Logf("%-14s %-22s %-3s %s via %s remontée %.0f traverse %d", f.Map, f.Name, rwy, r.holdText(rwy), strings.Join(r.Via, ", "), r.Lost, len(x))
				}
			}
		}
	}
	t.Logf("%d plans, %d itinéraires, %d avec un point d'arrêt nommé, %d impossibles, %d avec traversée, %d sans itinéraire sur les plans d'OpenStreetMap", n, ok, named, bad, cross, osm)
	if bad > 80 {
		t.Errorf("%d pistes sans itinéraire", bad)
	}
}
