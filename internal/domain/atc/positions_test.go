package atc_test

import (
	"reflect"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Every position the engine keeps in metres around the airfield it follows, and what becomes of it when
// the airfield changes. A new one goes here and in State.Rebase, or is kept as a geo.LatLon.
var positions = map[string]string{
	"State.LastPos":  "converted",
	"Cas.Pos":        "converted",
	"Track.Pos":      "converted",
	"sample.P":       "converted",
	"Pilot.Stand":    "converted",
	"Pilot.Gone":     "converted",
	"TaxiRoute.Pos":  "route on the ground: forgotten",
	"TaxiRoute.Path": "route on the ground: forgotten",
	"Crossing.In":    "route on the ground: forgotten",
	"Crossing.Out":   "route on the ground: forgotten",
	"Mission.At":     "in the frame of Mission.base, the airfield it was given from",
}

// findPositions notes the fields of t, and of all it leads to, that are kept in metres.
func findPositions(t reflect.Type, field string, seen map[reflect.Type]bool, found map[string]bool) {
	switch t {
	case reflect.TypeFor[geo.Vec]():
		found[field] = true
		return
	case reflect.TypeFor[geo.Airfield](), reflect.TypeFor[geo.Zone](): // fixed data
		return
	}
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		findPositions(t.Elem(), field, seen, found)
	case reflect.Struct:
		if seen[t] {
			return
		}
		seen[t] = true
		for f := range t.Fields() {
			findPositions(f.Type, t.Name()+"."+f.Name, seen, found)
		}
	}
}

func TestPositionsListed(t *testing.T) {
	found := map[string]bool{}
	findPositions(reflect.TypeFor[atc.Engine](), "", map[reflect.Type]bool{}, found)
	for f := range found {
		if positions[f] == "" {
			t.Errorf("%s is in metres around the airfield followed: convert it in State.Rebase, and say so here", f)
		}
	}
	for f := range positions {
		if !found[f] {
			t.Errorf("%s no longer exists", f)
		}
	}
}

// What has not moved stays where it is, whatever airfield or runway Ogma follows. Each change is
// checked: a return to the first airfield would hide a position that is never converted.
func TestPositionsStay(t *testing.T) {
	field := func(n string) *geo.Airfield {
		f := geo.FieldNamed("Golfe Persique", n)
		if f == nil {
			t.Fatal("unknown airfield: ", n)
		}
		return f
	}
	first := field("Al Dhafra")
	e, now := atc.New(first), time.Unix(1e9, 0)
	at := geo.Vec{X: 21000, Y: 4300}
	lat, lon := first.Geo(at)
	for i := range 3 { // a few positions in the history
		o := traffic.Obs{ID: "1", Lat: lat, Lon: lon, AltM: 900, AGLm: 800}
		e.Tr.SetOwn(o, now.Add(time.Duration(i)*time.Second))
		e.Tr.Put(o, now.Add(time.Duration(i)*time.Second))
		e.Tr.PutShip(o, now.Add(time.Duration(i)*time.Second))
	}
	e.Cas, e.LastPos = &model.Cas{Pos: at}, at
	p, side := e.Pilot("own", "Colt 1-1"), e.SidePilot("awacs")
	check := func(when string, parked bool) {
		t.Helper()
		ok := func(what string, v geo.Vec) {
			t.Helper()
			if d := first.Local(e.F.Geo(v)).Sub(at).Len(); d > 1 {
				t.Errorf("%s: %s moved by %.0f m", when, what, d)
			}
		}
		for what, x := range map[string]*traffic.Track{"the player": e.Tr.Own, "another aircraft": e.Tr.Others["1"], "a ship": e.Tr.Ships["1"]} {
			ok(what, x.Pos)
			if len(x.Hist) < 2 {
				t.Errorf("%s: no history for %s", when, what)
			}
			for _, h := range x.Hist {
				ok(what+", before", h.P)
			}
		}
		ok("the target", e.Cas.Pos)
		ok("the last position", e.LastPos)
		for who, q := range map[string]*model.Pilot{"pilot": p, "AWACS": side} {
			if q == side || parked {
				ok("the parking spot, "+who, *q.Stand)
				ok("the aircraft that left, "+who, q.Gone["2"])
			}
		}
	}
	for _, q := range []*model.Pilot{p, side} {
		v := at
		q.Stand, q.Gone = &v, map[string]geo.Vec{"2": at}
	}
	check("at first", true)
	for _, s := range []*geo.Airfield{first.Strips[1], first.Strips[0], first.Strips[1]} {
		if e.Strips.SetStrip(s); e.F != s {
			t.Fatal("runway not changed")
		}
		check("runway "+s.RwyA, true)
	}
	for _, n := range []string{"Abu Dhabi", "Al Ain", "Al Dhafra"} {
		e.SetField(field(n))
		if p.Stand != nil || p.Gone != nil {
			t.Error("the parking spot of another airfield is kept")
		}
		check(n, false)
	}
}
