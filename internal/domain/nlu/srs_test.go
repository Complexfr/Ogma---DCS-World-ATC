package nlu

import (
	"testing"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

func TestMisheardBatumi(t *testing.T) {
	kob := geo.FieldNamed("Caucase", "Kobuleti")
	for _, c := range []struct{ say, svc, intent string }{
		{"Colt one one batch meter war in final runway three one.", station.Tower, "final"},
		{"called one one re bat meter work request any", station.Tower, "landing"},
		{"Colt one one but meter work down wind runway one three", station.Tower, "downwind"},
		{"But to me ground complex request learning.", station.Ground, "landing"},
	} {
		p := Parse(c.say, "Colt 1-1", nil, kob)
		if p.Station != geo.Batumi || p.Svc != c.svc || p.Intent != c.intent {
			t.Errorf("%q : %+v", c.say, p)
		}
	}
}

// The digits of the callsign, kept when the phrase is read again by sound, are not a runway.
func TestCallsignBySound(t *testing.T) {
	q := Parse("Rollway zero nine, clear for Tikov, colt one one.", "Colt 1-1", nil, nil)
	if q.Intent != "takeoff" || q.Runway == "11" {
		t.Errorf("intent %q, runway %q, norm %q", q.Intent, q.Runway, q.Norm)
	}
}
