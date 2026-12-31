package atc

import (
	"testing"

	"ogma/internal/domain/geo"
)

// Mission wind: the runway in use faces the wind, everywhere.
func TestRunwayIntoWind(t *testing.T) {
	senaki := geo.FieldNamed("Caucase", "Senaki")
	if senaki == nil {
		t.Fatal("Senaki missing")
	}
	e := New(senaki)
	set := func(dir, kt float64) string {
		e.WindOK, e.WindDir, e.WindKt = true, dir, kt
		arr, dep := e.Runways()
		return arr + "/" + dep
	}
	for _, x := range []struct {
		dir, kt float64
		want    string
	}{{270, 8, "27/27"}, {270, 2, "27/27"}, {90, 4, "09/09"}, {180, 12, "09/09"}, {0, 12, "09/09"}, {280, 3, "27/27"}} {
		if g := set(x.dir, x.kt); g != x.want {
			t.Errorf("wind %v/%v: %s instead of %s", x.dir, x.kt, g, x.want)
		}
	}
	// Batumi: arrivals from the sea and departures towards it, unless there is a steady wind.
	e.SetField(geo.Batumi)
	if g := set(300, 6); g != "13/31" {
		t.Error(g)
	}
	if g := set(300, 9); g != "31/31" {
		t.Error(g)
	}
	if g := set(120, 9); g != "13/13" {
		t.Error(g)
	}
	// Every single-runway airfield: never more than 6 knots of tailwind.
	for _, f := range geo.Fields {
		e := New(f)
		for d := 0.0; d < 360; d += 30 {
			e.WindOK, e.WindDir, e.WindKt = true, d, 12
			arr, dep := e.Runways()
			if m := f.CalmTail(6); e.Tail(arr) > m || e.Tail(dep) > m {
				t.Errorf("%s: wind %v, runways %s %s", f.Name, d, arr, dep)
			}
		}
	}
}
