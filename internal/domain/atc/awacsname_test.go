package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

func TestAwacsSpeaks(t *testing.T) {
	r := simkit.NewRig(t, "ramp")
	r.E.Awacs = "Overlord"
	r.Last = ""
	if m := r.E.Receive(r.P, "Overlord, Colt 1-1, radio check", []float64{geo.SideFreqs["Caucase"][station.Awacs][0]}); m != "" || !strings.Contains(r.Last, "Overlord") || strings.Contains(r.Last, "Magic") {
		t.Errorf("%q %q", m, r.Last)
	}
	for _, n := range []string{"Overlord", "Wizard", "Focus", "Darkstar", "Magic"} {
		if x := nlu.Phonemize(n); len(x) == 0 || len(x[0]) < 4 {
			t.Error("unpronounceable", n, x)
		}
	}
}
