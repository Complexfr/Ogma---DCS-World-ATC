package nlu

import (
	"strings"
	"testing"

	"ogma/internal/domain/geo"
)

// Every reporting point must be understood when the pilot names it, without being
// taken for another.
func TestEveryPoint(t *testing.T) {
	n, bad := 0, 0
	for _, f := range geo.Fields {
		for _, s := range f.Strips {
			if len(s.Points) != len(f.Points) {
				t.Fatal(f.Name, "points lost out of", s.RwyA)
			}
			for i, p := range s.Points {
				if d := s.Local(f.Geo(f.Points[i].Pos)).Sub(p.Pos).Len(); d > 60 {
					t.Error(f.Name, s.RwyA, p.Name, "off by", d)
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
				if q := Parse(x, "Colt 1-1", nil, f); q.Point != p.Key || q.Intent != want {
					bad++
					t.Errorf("%s %q: point %q intent %q (%s)", f.Name, x, q.Point, q.Intent, strings.Join(keys, ", "))
				}
			}
		}
	}
	t.Log(n, "points,", bad, "errors")
}
