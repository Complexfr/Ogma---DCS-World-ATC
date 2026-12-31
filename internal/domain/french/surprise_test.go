package french

import (
	"testing"
)

func TestSurpriseFrench(t *testing.T) {
	bad := map[string]bool{}
	for _, w := range []string{"mayday mayday mayday, Uzi 1-1, engine failure, 12 miles north, request immediate landing", "hydraulic failure, electrical failure, fire warning light", "roger mayday, runway 13, cleared to land, emergency services standing by",
		"runway 13 closed, emergency traffic on the runway, expect 5 minutes", "runway 13 closed, debris on the runway, expect 5 minutes", "runway 13 closed, vehicle on the runway, expect 5 minutes", "runway 13 closed, disabled aircraft on the runway, expect 5 minutes", "runway vacated, thank you", "roger, emergency services will meet you"} {
		ToFrench("Uzi 1-1, "+w, "Uzi 1-1", func(x string) { bad[x] = true })
	}
	if len(bad) > 0 {
		t.Error(bad)
	}
}
