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
