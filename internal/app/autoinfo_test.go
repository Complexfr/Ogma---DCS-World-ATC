package app

import (
	"strings"
	"testing"

	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// On the self-announce frequency, no controller hears, answers or changes map, and the
// window says why. Every country of the map is in the list.
func TestSelfAnnounceSilent(t *testing.T) {
	a := newApp(t.TempDir())
	for _, m := range []string{"Caucase", "Syrie", "Normandie"} {
		for _, f := range geo.Fields {
			if f.Map == m {
				a.E.SetField(f)
				break
			}
		}
		a.E.Theatre = geo.Theatre{Map: m}
		n := 0
		for _, z := range geo.Zones {
			if z.Map != m {
				continue
			}
			n++
			if len(a.E.Listeners(z.FreqA)) > 0 || multi.AtcFreq(a.E, z.FreqA[0]) || a.E.Remap(z.FreqA) {
				t.Error(m, z.Name, "a station listens on", z.FreqA)
			}
			said := a.E.Receive(a.Own(), "Batumi Tower, Colt 1-1, inbound", z.FreqA)
			if !strings.Contains(said, "auto-info militaire") || a.Field.DeafHelp(z.FreqA) != "" {
				t.Error(m, z.Name, said)
			}
		}
		v := core.FieldView(a.E, a.E.F, a.Own())
		if l := v["route"].([]map[string]any); len(l) != n || l[0]["land"] != geo.ZoneOf[a.E.F].Name {
			t.Error(m, l)
		}
	}
}

func TestSelfAnnounceAsked(t *testing.T) {
	a, do := zonePage(t)
	if e := do("put", -1, zoneJSON("Marville", station.Civil, geo.ZoneOf[geo.Batumi].FreqA[0])); !strings.Contains(e, "auto-info") {
		t.Error("zone drawn on it:", e)
	}
	_ = a
}
