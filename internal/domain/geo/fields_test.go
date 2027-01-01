package geo

import (
	"math"
	"testing"
)

func TestFieldsData(t *testing.T) {
	if len(Fields) < 250 {
		t.Fatal(len(Fields), "airfields")
	}
	var all []*Airfield
	for _, f := range Fields {
		all = append(all, f.Strips...)
	}
	for _, f := range all {
		n := 0
		for _, r := range f.RwyA {
			if r >= '0' && r <= '9' {
				n = n*10 + int(r-'0')
			}
		}
		if d := math.Abs(AngDiff(f.Course-f.MagVar, float64(n)*10)); d > 25 {
			t.Errorf("%s: runway %s, magnetic heading %.0f", f.Name, f.RwyA, Norm360(f.Course-f.MagVar))
		}
		if f.Length < 300 || f.Length > 5500 || f.MaxFt < f.CircuitFt || float64(f.CircuitFt) < f.ElevFt+500 {
			t.Errorf("%s: length %.0f, pattern %d, max %d, elevation %.0f", f.Name, f.Length, f.CircuitFt, f.MaxFt, f.ElevFt)
		}
		if f.Runway(f.RwyA) != f.RwyA || f.Runway(f.RwyB) != f.RwyB {
			t.Errorf("%s: runways %s %s mixed up", f.Name, f.RwyA, f.RwyB)
		}
	}
}
