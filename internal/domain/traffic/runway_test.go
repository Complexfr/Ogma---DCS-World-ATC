package traffic

import (
	"testing"
	"time"

	"ogma/internal/domain/geo"
)

// A flying aircraft that stops dead is no longer there; a parked aircraft is.
func TestFrozenPlane(t *testing.T) {
	tr, now := New(geo.Batumi), time.Unix(1e9, 0)
	put := func(id string, d float64) {
		la, lo := geo.Batumi.Geo(geo.Batumi.From("13", d, 0))
		tr.Put(Obs{ID: id, Type: "F-16C_50", Lat: la, Lon: lo, AltM: 3400, AGLm: -1}, now)
	}
	d := 9000.0
	step := func(sec int, v float64) {
		for ; sec > 0; sec-- {
			d -= v
			now = now.Add(time.Second)
			put("vol", d)
			put("fixe", 20000)
		}
	}
	step(10, 150)
	if len(tr.List()) != 2 {
		t.Fatal("two aircraft expected")
	}
	step(10, 0)
	if len(tr.List()) != 2 {
		t.Error("removed too early: a short dropout erases nobody")
	}
	step(10, 0)
	if l := tr.List(); len(l) != 1 || l[0].ID != "fixe" {
		t.Error("the frozen aircraft still counts")
	}
	step(2, 150)
	if len(tr.List()) != 2 {
		t.Error("the aircraft that moves again must come back")
	}
}
