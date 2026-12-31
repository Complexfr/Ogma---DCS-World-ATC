package simkit

import (
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/station"
)

// HeardMsg fails the test if a message of a station without an airfield has no
// French translation.
func HeardMsg(t testing.TB, p *model.Pilot, s string) {
	if p == nil || p.Svc == "" || !station.IsSide(p.Svc) {
		return
	}
	french.ToFrench(s, p.Callsign, func(x string) {
		slip := strings.HasPrefix(s, x+", correction, ") // wrong callsign said on purpose
		if station.SideNames[p.Svc] != x && !model.ReExact.MatchString(x) && !slip {
			t.Errorf("no French for %q in %q", x, s)
		}
	})
}
