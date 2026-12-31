package app

import (
	"testing"

	"ogma/internal/app/voices"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Every calibration phrase, spoken properly, is understood.
func TestCalibPhrases(t *testing.T) {
	for _, p := range voices.CalibPhrases {
		if s := p.Shown("Batumi", "Colt 1-1"); !p.Check(s, "Colt 1-1", geo.Batumi) {
			e := atc.New(geo.Batumi)
			x := e.Pilot("own", "Colt 1-1")
			x.Phase = p.Phase
			t.Errorf("%q want %s: %+v", s, p.Intent, nlu.Parse(s, "Colt 1-1", e.Prior(x), geo.Batumi))
		}
	}
}
