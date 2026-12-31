package app

import (
	"testing"

	"ogma/internal/domain/analysis"
)

func TestDebrief(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.RealFreq = false
	a.hear("Batumi Ground, Colt 1-1, request taxi", "")
	a.hear("okay", "")
	v := a.flights("").(map[string]any)["flights"].([]analysis.Flight)
	if len(v) != 1 || v[0].Said != 2 || v[0].Score == 0 || v[0].Faults["indicatif"] != 1 {
		t.Fatalf("%+v", v)
	}
	if f := a.flights(v[0].ID).(map[string]any)["flights"].([]analysis.Flight)[0]; len(f.Lines) != 3 || f.Lines[0].Grade == nil {
		t.Fatalf("%+v", f)
	}
}
