package dcs

import (
	"testing"

	"ogma/internal/domain/atc/model"
)

func TestShipExport(t *testing.T) {
	m := ExportMsg{L: [][]any{{"1", "CVN_73", "Unit", 42.0, 40.0, 0.0, "Allies", 3.0, 90.0}, {"2", "Su-27", "", 42.0, 41.0, 5000.0, "Enemies", 1.0, 10.0}, {"3", "F-15C", "", 42.0, 41.0, 5000.0}}}
	l, s := m.Objects()
	if len(l) != 2 || len(s) != 1 || s[0].Hdg != 90 || l[0].Side != "Enemies" {
		t.Error(l, s)
	}
	a := Acmi{}
	a.Line("a1,T=1|2|3|0|0|90,Type=Sea+Watercraft+AircraftCarrier,Name=CVN-73,Coalition=Enemies,Heading=90")
	if _, s := a.Objects(); len(s) != 1 || s[0].Hdg != 90 || !model.ReCarrier.MatchString(s[0].Type) {
		t.Error(s)
	}
}

// The helicopter of a mod, seen by the script of DCS or by Tacview. A script from before this
// field sends nine values, and a plane or a vehicle stays what it is.
func TestHelicopterExport(t *testing.T) {
	row := func(typ string, x ...any) []any {
		return append([]any{"1", typ, "", 42.0, 41.0, 900.0, "Allies"}, x...)
	}
	planes, _ := ExportMsg{L: [][]any{row("Helo A", 1.0, 0.0, 2.0), row("Plane A", 1.0, 0.0, 1.0), row("Old A", 1.0, 0.0), row("Tank A", 2.0, 0.0, 2.0)}}.Objects()
	a := Acmi{}
	a.Line("a1,T=1|2|3,Type=Air+Rotorcraft,Name=Helo B")
	a.Line("a2,T=1|2|3,Type=Air+FixedWing,Name=Plane B")
	more, _ := a.Objects()
	got := map[string]bool{}
	for _, o := range append(planes, more...) {
		got[o.Type] = o.Heli
	}
	for typ, want := range map[string]bool{"Helo A": true, "Plane A": false, "Old A": false, "Helo B": true, "Plane B": false} {
		if heli, ok := got[typ]; !ok || heli != want {
			t.Errorf("%s: helicopter is %v", typ, !want)
		}
	}
}
