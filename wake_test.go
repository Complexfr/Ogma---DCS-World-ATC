package main

import (
	"testing"
	"time"
)

func TestWakeAndFuel(t *testing.T) {
	r := newRig(t, "hold")
	pos := batumi.From("31", -batumi.Length-1.5*nm, 0)
	put := func() {
		for i := 3; i >= 0; i-- {
			la, lo := batumi.Geo(pos.Add(dirVec(batumi.RwyHdg("31")).Mul(-80 * float64(i))))
			r.e.Tr.Put(Obs{ID: "gros", Type: "C-17A", Lat: la, Lon: lo, AltM: 600, AGLm: 600}, r.now.Add(-time.Duration(i)*time.Second))
		}
	}
	put()
	if w := r.e.wake(&Pilot{Rwy: "31"}, true); w == "" {
		t.Error("sillage oublié")
	}
	r = newRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, bingo fuel")
	r.want("minimum fuel, no delay expected")
	r = newRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, emergency fuel")
	r.want("roger mayday")
}
