package atc_test

import (
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit/simkit"
)

func TestWakeAndFuel(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	pos := geo.Batumi.From("31", -geo.Batumi.Length-1.5*geo.Nm, 0)
	put := func() {
		for i := 3; i >= 0; i-- {
			la, lo := geo.Batumi.Geo(pos.Add(geo.DirVec(geo.Batumi.RwyHdg("31")).Mul(-80 * float64(i))))
			r.E.Tr.Put(traffic.Obs{ID: "gros", Type: "C-17A", Lat: la, Lon: lo, AltM: 600, AGLm: 600}, r.Now.Add(-time.Duration(i)*time.Second))
		}
	}
	put()
	if w := r.E.Runway.Wake(&model.Pilot{Rwy: "31"}, true); w == "" {
		t.Error("wake forgotten")
	}
	r = simkit.NewRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, bingo fuel")
	r.Want("minimum fuel, no delay expected")
	r = simkit.NewRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, emergency fuel")
	r.Want("roger mayday")
}
