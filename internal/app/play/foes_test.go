package play

import (
	"testing"

	"ogma/internal/domain/geo"
)

// Every map has opponents for the three levels of a campaign.
func TestFoes(t *testing.T) {
	for _, c := range []struct {
		land, side string
		level      int
		want       string
	}{{"Caucase", "blue", 0, "MiG-21Bis"}, {"Caucase", "red", 2, "F-15C"}, {"Normandie", "blue", 2, "Bf-109K-4"}, {"La Manche", "red", 1, "P-51D"}} {
		x := Campaign{}
		x.Ask.Map, x.Ask.Side, x.Ask.Level = c.land, c.side, c.level
		if g := x.foe(); g != c.want {
			t.Errorf("%+v: %s", c, g)
		}
	}
	for _, l := range geo.Lands {
		if len(l.Blue) == 0 || len(l.Red) == 0 || l.Traffic == "" || l.Day == "" {
			t.Errorf("%+v", l)
		}
	}
}
