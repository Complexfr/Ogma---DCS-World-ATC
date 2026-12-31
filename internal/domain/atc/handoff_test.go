package atc

import (
	"testing"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

func TestFlight24Dec(t *testing.T) {
	kob := geo.FieldNamed("Caucase", "Kobuleti")
	for _, c := range []struct{ say, intent string }{
		{"Colt one in base.", "base"}, {"Colt one one in bays", "base"}, {"Colt one one Dunwin runway zero seven", "downwind"},
		{"Colt one one is for touching", "landing"}, {"Colt one one a bird.", "abortapp"}, {"Abort, abort, abort.", "abortapp"}, {"Colt one one, cancel last request.", "abortapp"},
		{"Colt one one console last request", "abortapp"}, {"Colt one one agree.", "affirm"}, {"We'll report in base", "ack"},
		{"Colt one one adding a zero nine zero turning left runway zero seven", "position"}, {"Alt one one turning right to zero seven zero.", "position"},
		{"Colt one one good day to ships F eighteen request over a break", "overhead"},
	} {
		if p := nlu.Parse(c.say, "Colt 1-1", nil, kob); p.Intent != c.intent || p.Score < 0.72 || p.Station != nil {
			t.Errorf("%q : %+v", c.say, p)
		}
	}
	last := "radar contact, vectors for visual approach runway 07, turn right heading 265, altitude 3000 feet"
	for s, ok := range map[string]bool{"2653 thousand feet": true, "heading 265 3 thousand feet": true, "heading 180": false, "mm": false} {
		if echoes(s, last) != ok {
			t.Error(s)
		}
	}
}
