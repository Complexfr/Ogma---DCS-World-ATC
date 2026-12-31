package atc

import (
	"testing"

	"ogma/internal/domain/geo"
)

func TestShipsAfterCallsign(t *testing.T) {
	e := New(geo.FieldNamed("Syrie", "Ramat David"))
	p := e.Pilot("own", "Nomad 1-1")
	e.Hear(p, "Ramid David Tower on a way one one, three ships request uh line up on a way zero nine.")
	if p.Flight != 3 {
		t.Error("flight of", p.Flight)
	}
}
