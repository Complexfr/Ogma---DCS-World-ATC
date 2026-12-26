package main

import (
	"strings"
	"testing"
)

// Chaque point de report doit être compris quand le pilote le nomme, sans être
// pris pour un autre.
func TestEveryPoint(t *testing.T) {
	n, bad := 0, 0
	for _, f := range fields {
		for _, s := range f.Strips {
			if len(s.Points) != len(f.Points) {
				t.Fatal(f.Name, "points perdus sur", s.RwyA)
			}
			for i, p := range s.Points {
				if d := s.Local(f.Geo(f.Points[i].Pos)).Sub(p.Pos).Len(); d > 60 {
					t.Error(f.Name, s.RwyA, p.Name, "décalé de", d)
				}
			}
		}
		if f.Map == "Caucase" {
			continue
		}
		var keys []string
		for _, p := range f.Points {
			keys = append(keys, p.Key)
		}
		for _, p := range f.Points {
			n++
			for x, want := range map[string]string{
				f.Name + " Tower, Colt 1-1, over " + p.Name + ", 2000 feet, request landing": "landing",
				f.Name + " Tower, Colt 1-1, point " + p.Name:                                 "position",
			} {
				if q := parse(x, "Colt 1-1", nil, f); q.Point != p.Key || q.Intent != want {
					bad++
					t.Errorf("%s %q : point %q intention %q (%s)", f.Name, x, q.Point, q.Intent, strings.Join(keys, ", "))
				}
			}
		}
	}
	t.Log(n, "points,", bad, "erreurs")
}
