package atc

import (
	"testing"

	"ogma/internal/domain/atc/tactical"
)

func TestAreaKind(t *testing.T) {
	for _, c := range []struct {
		name, label string
		top         int
		kind        string
	}{
		{"No Fly Zone Bravo", "Bravo", 0, "non"}, {"NOFLYZONE", "", 0, "non"}, {"NFZ-2", "2", 0, "non"}, {"NO_FLY Damascus below FL150", "Damascus", 15000, "non"},
		{"Restricted Area R-12", "R 12", 0, "non"}, {"Zone interdite Dôme", "Dome", 0, "non"}, {"ROZ Eagle", "Eagle", 0, "non"}, {"Prohibited airspace", "", 0, "non"},
		{"Bombing Range", "", 0, "tir"}, {"Range Bravo", "Bravo", 0, "tir"}, {"Champ de tir Nord", "Nord", 0, "tir"}, {"Kobuleti range", "Kobuleti", 0, "tir"},
		{"redair", "", 0, ""}, {"musique 1", "", 0, ""}, {"SA-10 range", "", 0, ""}, {"SAM range ring", "", 0, ""}, {"in range", "", 0, ""}, {"Enter range", "", 0, ""},
		{"Fly by tower", "", 0, ""}, {"fuite", "", 0, ""}, {"CONTESTED ZONE - ARIANE-1", "", 0, ""}, {"orange zone", "", 0, ""}, {"AWACS-1", "", 0, ""}, {"tirailleurs", "", 0, ""}, {"range 40 nm", "", 0, ""},
	} {
		label, top, isRange, ok := tactical.AreaKind(c.name)
		kind := ""
		if ok {
			kind = map[bool]string{true: "tir", false: "non"}[isRange]
		}
		if kind != c.kind || ok && (label != c.label || top != c.top) {
			t.Errorf("%q : %q %d %q", c.name, label, top, kind)
		}
	}
}
