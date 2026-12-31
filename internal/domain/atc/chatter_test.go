package atc

import (
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

func TestVoices(t *testing.T) {
	e := New(geo.Batumi)
	seen := map[int]string{}
	for _, svc := range []string{station.Tower, station.Ground, station.Approach, "atis"} {
		v := e.Banter.VoiceOf(&model.Pilot{Svc: svc})
		if seen[v] != "" {
			t.Errorf("%s and %s have the same voice", svc, seen[v])
		}
		seen[v] = svc
	}
}
