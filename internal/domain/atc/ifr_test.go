package atc

import (
	"testing"

	"ogma/internal/domain/atc/civil"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

func TestProcedureIntents(t *testing.T) {
	for _, c := range []struct{ s, want string }{
		{"request IFR clearance to Senaki", "ifr"}, {"request clearance to Kobuleti", "ifr"}, {"request I L S approach runway 13", "ifr"}, {"request PAR approach", "ifr"},
		{"request GCA", "ifr"}, {"request descent to 5000 feet", "level"}, {"request flight level 200", "level"}, {"request angels 15", "level"}, {"request holding", "holding"},
		{"localizer established", "final"}, {"established ILS", "final"}, {"going missed", "goaround"}, {"cancel IFR", "cancelifr"}, {"request orbit left", "orbit"},
		{"request flight following", "follow"}, {"request simulated flameout", "sfo"}, {"high key", "highkey"}, {"low key", "lowkey"}, {"request cross runway 13", "crossrwy"},
		{"holding short runway 13", "ready"}, {"request landing", "landing"}, {"cleared to land runway 13", "landing"}, {"going around", "goaround"}, {"request vectors", "vectors"},
	} {
		if q := nlu.Parse("Colt 1-1 "+c.s, "Colt 1-1", nil, geo.Batumi); q.Intent != c.want {
			t.Errorf("%q -> %s %.2f [%s], want %s", c.s, q.Intent, q.Score, q.Norm, c.want)
		}
	}
	for s, v := range map[string]int{"flight level 1 6 0": 16000, "flight level 240": 24000, "angels 15": 15000, "5 thousand feet": 5000, "5000 feet": 5000, "1 2 thousand 5 hundred": 12500} {
		if g := civil.LevelOf(s); g != v {
			t.Errorf("%q -> %d", s, g)
		}
	}
}
