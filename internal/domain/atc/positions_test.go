package atc_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

const converted = "converted"

// Every place where the engine keeps a position in metres around the airfield it follows, and what becomes
// of it when the airfield changes. A new one goes here and in State.Rebase, or is kept as a geo.LatLon.
var positions = map[string]string{
	"LastPos":                           converted,
	"Cas.Pos":                           converted,
	"Tr.Own.Pos":                        converted,
	"Tr.Own.Hist.P":                     converted,
	"Tr.Others.Pos":                     converted,
	"Tr.Others.Hist.P":                  converted,
	"Tr.Ships.Pos":                      converted,
	"Tr.Ships.Hist.P":                   converted,
	"Pilots.Stand":                      converted,
	"Pilots.Gone":                       converted,
	"Side.Stand":                        converted,
	"Side.Gone":                         converted,
	"Pilots.Hold.Pos":                   "route on the ground: forgotten",
	"Pilots.Hold.Path":                  "route on the ground: forgotten",
	"Pilots.Cross.In":                   "route on the ground: forgotten",
	"Pilots.Cross.Out":                  "route on the ground: forgotten",
	"Side.Hold.Pos":                     "never filled: no route on the ground is given by a station without an airfield",
	"Side.Hold.Path":                    "never filled: no route on the ground is given by a station without an airfield",
	"Side.Cross.In":                     "never filled: no route on the ground is given by a station without an airfield",
	"Side.Cross.Out":                    "never filled: no route on the ground is given by a station without an airfield",
	"Engine.Tasks.Mission.At":           "in the frame of Mission.base, the airfield it was given from",
	"Engine.AwacsDesk.Tasks.Mission.At": "in the frame of Mission.base, the airfield it was given from",
	"Engine.Surprises.Tasks.Mission.At": "in the frame of Mission.base, the airfield it was given from",
}

// room is one place where a position is kept, and the positions found there.
type room struct {
	path string
	at   []geo.Vec
}

// rooms lists the places reached from a type, by the path that leads to each: two fields of the same type
// are two places. Values comes along to read what is there; a nil one has no position to give.
func rooms(t reflect.Type, vs []reflect.Value, path []string, on []reflect.Type) (l []room) {
	switch t {
	case reflect.TypeFor[geo.Vec]():
		r := room{path: strings.Join(path, ".")}
		for _, v := range vs {
			r.at = append(r.at, v.Interface().(geo.Vec))
		}
		return []room{r}
	case reflect.TypeFor[geo.Airfield](), reflect.TypeFor[geo.Zone](): // fixed data
		return nil
	}
	var in []reflect.Value
	switch t.Kind() {
	case reflect.Pointer:
		for _, v := range vs {
			if !v.IsNil() {
				in = append(in, v.Elem())
			}
		}
		return rooms(t.Elem(), in, path, on)
	case reflect.Slice, reflect.Array:
		for _, v := range vs {
			for i := range v.Len() {
				in = append(in, v.Index(i))
			}
		}
		return rooms(t.Elem(), in, path, on)
	case reflect.Map:
		for _, v := range vs {
			for _, k := range v.MapKeys() {
				x := reflect.New(t.Elem()).Elem() // a value of a map has no address
				x.Set(v.MapIndex(k))
				in = append(in, x)
			}
		}
		return rooms(t.Elem(), in, path, on)
	case reflect.Struct:
		if slices.Contains(on, t) { // a loop: State.Peers is made of State
			return nil
		}
		on = append(slices.Clone(on), t)
		for i := range t.NumField() {
			in = nil
			for _, v := range vs {
				in = append(in, testkit.Field(v, i))
			}
			next := path
			if !t.Field(i).Anonymous {
				next = append(slices.Clone(path), t.Field(i).Name)
			}
			l = append(l, rooms(t.Field(i).Type, in, next, on)...)
		}
	}
	return
}

// stateRooms are those of the state, with what is in e.
func stateRooms(e *atc.Engine) []room {
	return rooms(reflect.TypeFor[desk.State](), []reflect.Value{reflect.ValueOf(e.State).Elem()}, nil, nil)
}

func TestPositionsListed(t *testing.T) {
	e := atc.New(geo.Batumi)
	found := map[string]bool{}
	// Outside the state, the pilots and the state itself are those already seen.
	seen := []reflect.Type{reflect.TypeFor[desk.State](), reflect.TypeFor[model.Pilot]()}
	for _, r := range slices.Concat(stateRooms(e), rooms(reflect.TypeFor[atc.Engine](), nil, []string{"Engine"}, seen)) {
		found[r.path] = true
		if positions[r.path] == "" {
			t.Errorf("%s is in metres around the airfield followed: convert it in State.Rebase, and say so here", r.path)
		}
	}
	for p := range positions {
		if !found[p] {
			t.Errorf("%s no longer exists", p)
		}
	}
}

// What has not moved stays where it is, whatever airfield or runway Ogma follows. Each change is checked:
// a return to the first airfield would hide a position that is never converted. Every place of the list is
// looked at, so that a new one needs a position here.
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
	for _, q := range []*model.Pilot{p, side} {
		v := at
		q.Stand, q.Gone = &v, map[string]geo.Vec{"2": at}
	}
	check := func(when string, sameField bool) {
		t.Helper()
		for _, r := range stateRooms(e) {
			if positions[r.path] != converted {
				continue
			}
			if len(r.at) == 0 && (sameField || !strings.HasPrefix(r.path, "Pilots.")) {
				t.Errorf("%s: no position in %s, give it one above", when, r.path)
			}
			for _, v := range r.at {
				if d := first.Local(e.F.Geo(v)).Sub(at).Len(); d > 1 {
					t.Errorf("%s: %s moved by %.0f m", when, r.path, d)
				}
			}
		}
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
