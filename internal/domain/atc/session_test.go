package atc_test

import (
	"reflect"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/testkit"
)

// The engine of another player follows the options and the weather of the one who runs Ogma.
func TestShare(t *testing.T) {
	host, guest := atc.New(geo.Batumi), atc.New(geo.FieldNamed("Caucase", "Kutaisi"))
	testkit.Fill(&host.Options)
	testkit.Fill(&host.Conditions)
	host.Book, host.NoFly, host.Presets = &model.Book{}, []model.NoFly{{Name: "Alpha"}}, &desk.PresetBook{}
	host.Order = func(string, ...string) {}
	guest.Share(host)
	want := host.Options
	want.Moods = false // the other players hear the standard controllers
	if guest.Options != want {
		t.Errorf("options %+v, want %+v", guest.Options, want)
	}
	for w, h, i := reflect.ValueOf(guest.World), reflect.ValueOf(host.World), 0; i < h.NumField(); i++ {
		if n := h.Type().Field(i).Name; h.Field(i).IsNil() || w.Field(i).Pointer() != h.Field(i).Pointer() { // the same one, not a copy
			t.Errorf("%s is not shared", n)
		}
	}
	weather := host.Conditions
	weather.WindDir = guest.WindDir // magnetic: checked below
	if !reflect.DeepEqual(guest.Conditions, weather) || !guest.Freqs.Guest {
		t.Errorf("weather %+v, want %+v", guest.Conditions, weather)
	}
	north := func(e *atc.Engine) float64 { return geo.Norm360(e.WindDir + e.F.GridVar) }
	if d := geo.AngDiff(north(host), north(guest)); d > 0.01 || d < -0.01 {
		t.Errorf("the wind turned by %.1f degrees", d)
	}
	if guest.Order != nil {
		t.Error("the other players may not command the AI aircraft of the mission: see IaSeat")
	}
}

// A new session keeps the way out of the engine and the scores, and nothing else.
func TestRenew(t *testing.T) {
	now := time.Unix(1e9, 0)
	said, called := 0, 0
	e := atc.Open(geo.Batumi, desk.Ports{Now: func() time.Time { return now }, Out: func(*model.Pilot, string) { said++ }})
	e.Book, e.Force, e.French = &model.Book{}, "31", true
	e.Order = func(string, ...string) {}
	e.Hear(e.Pilot("own", "Colt 1-1"), "Batumi Tower, Colt 1-1, radio check")
	ports := reflect.ValueOf(&e.Ports).Elem()
	for i := range ports.NumField() { // one of our own for each: Open would answer for a port that is lost
		if f := ports.Field(i); f.IsNil() || ports.Type().Field(i).Name != "Out" && ports.Type().Field(i).Name != "Now" {
			var nothing []reflect.Value
			for x := range f.Type().Outs() {
				nothing = append(nothing, reflect.Zero(x))
			}
			f.Set(reflect.MakeFunc(f.Type(), func([]reflect.Value) []reflect.Value { called++; return nothing }))
		}
	}
	n := e.Renew()
	for i, l := 0, reflect.ValueOf(n.Ports); i < l.NumField(); i++ {
		f, before := l.Field(i), called
		if name := l.Type().Field(i).Name; name == "Out" || name == "Now" {
			continue
		} else if !f.IsNil() {
			in := make([]reflect.Value, f.Type().NumIn())
			for j := range in {
				in[j] = reflect.Zero(f.Type().In(j))
			}
			f.Call(in)
		}
		if called != before+1 {
			t.Errorf("the new session lost %s", l.Type().Field(i).Name)
		}
	}
	if said != 1 || n.Now() != now || n.Book != e.Book || n.F != e.F {
		t.Error("the new session lost what it must keep")
	}
	if n.Out(nil, ""); said != 2 {
		t.Error("nobody hears the new session")
	}
	if len(n.Pilots) != 0 || n.Force != "" || n.French || n.Order != nil || n.Air == e.Air {
		t.Error("the new session remembers the old one")
	}
}

// A message being spoken holds its pilot: after a change of airfield, the delay to read it back must
// still be noted on the pilot the engine follows.
func TestSamePilotOtherField(t *testing.T) {
	e := atc.New(geo.Batumi)
	p := e.Pilot("own", "Colt 1-1")
	e.SetField(geo.FieldNamed("Caucase", "Kutaisi"))
	if e.Pilots["own"] != p {
		t.Error("the change of airfield made another pilot")
	}
}
