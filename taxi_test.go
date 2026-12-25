package main

import (
	"math"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	for _, f := range fields {
		if f.Map != "Caucase" {
			continue
		}
		if f.net == nil {
			t.Errorf("%s : aucune voie", f.Name)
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
						t.Errorf("%s %s : pas de chemin depuis %s", f.Name, rwy, w.Name)
						continue
					}
					if r.Hold == "" {
						t.Errorf("%s %s : point d'arrêt sans nom depuis %s", f.Name, rwy, w.Name)
					}
					if _, c := f.Rel(rwy, r.Pos); math.Abs(c) < 45 {
						t.Errorf("%s %s : arrêt %s à %.0f m de l'axe", f.Name, rwy, r.Hold, c)
					}
				}
			}
		}
		for _, rwy := range []string{f.RwyA, f.RwyB} {
			if r := f.Route(f.Parking, rwy); r != nil {
				t.Logf("%-22s %-3s arrêt %-10s via %-30s remontée %.0f m", f.Name, rwy, r.Hold, strings.Join(r.Via, ", "), r.Lost)
			} else {
				t.Logf("%-22s %-3s rien depuis l'aire par défaut", f.Name, rwy)
			}
		}
	}
}

func TestProgressive(t *testing.T) {
	r := newRig(t, "parking")
	r.hear("request progressive taxi")
	r.want("request taxi first")
	r.hear("request taxi")
	r.want("holding point")
	r.run(25)
	r.hear("request progressive taxi")
	r.want("metres")
	r.run(3)
	r.hear("Batumi Ground, which way to the runway")
	r.want("metres")
	// Parti dans la mauvaise direction.
	r.s.Own.q = []wp{{batumi.From("13", -1200, -900), 0, 25, ""}}
	r.until(120, "égaré", r.said("off your taxi route"))
}
