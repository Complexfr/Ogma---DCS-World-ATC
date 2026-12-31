package french

import (
	"testing"
)

// Everything the chatter says exists in French.
func TestChatterFrench(t *testing.T) {
	bad := map[string]bool{}
	for _, s := range []string{"holding point runway 13, ready for departure", "hold short runway 13, traffic on the runway", "hold short runway 13, traffic on final", "holding short runway 13",
		"runway 13, wind 120 degrees 5 knots, cleared for takeoff", "airborne", "identified, report leaving the zone", "wilco", "leaving the zone", "frequency change approved, good day",
		"20 miles south west, inbound for landing", "identified, runway 13 in use, altimeter 29.92, QNH 1013", "contact Batumi Tower, 131.0, good day", "downwind runway 13", "report final runway 13",
		"5 mile final runway 13", "continue approach runway 13, traffic on the runway", "going around", "report downwind", "runway vacated", "taxi to parking via Alpha", "request taxi"} {
		ToFrench("Jedi 1-1, "+s, "Jedi 1-1", func(x string) { bad[x] = true })
	}
	if len(bad) > 0 {
		t.Error(bad)
	}
}
