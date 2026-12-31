package nlu

import (
	"strings"
	"testing"

	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
)

func TestSlotsFrench(t *testing.T) {
	for in, want := range map[string]string{"quel est mon créneau": "slot", "je demande un nouveau créneau": "new slot", "créneau manqué": "new slot"} {
		q := Parse(french.FromFrench("Batoumi Tour, Viper 1-1, "+in), "Viper 1-1", nil, geo.Batumi)
		if q.Intent != "slotq" || !strings.Contains(q.Norm, want) {
			t.Errorf("%q : %s, %q", in, q.Intent, q.Norm)
		}
	}
}
