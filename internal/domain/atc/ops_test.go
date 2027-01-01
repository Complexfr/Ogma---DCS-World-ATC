package atc_test

import (
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

func TestJtac(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Side1(station.Jtac, "Warrior, Colt 1-1, checking in, 2 by GBU-12", "no target within 40 miles")
	r.S.Scenario("targets")
	r.Run(2)
	r.Side1(station.Jtac, "Warrior, Colt 1-1, on station", "say when ready for 9 line")
	r.Side1(station.Jtac, "Colt 1-1, ready for nine line", "2 tanks, 1 armored vehicle and 1 truck")
	r.Want("friendlies south 2")
	r.Side1(station.Jtac, "Colt 1-1, in hot", "cleared hot")
	r.Run(14)
	r.Side1(station.Jtac, "Colt 1-1, off safe", "good effect")
	r.Side1(station.Jtac, "Colt 1-1, checking out", "good day")
}

// The target of the JTAC stays where it is when Ogma follows another airfield.
func TestJtacOtherField(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.S.Scenario("targets")
	r.Run(2)
	r.Side1(station.Jtac, "Warrior, Colt 1-1, on station", "say when ready for 9 line")
	r.Side1(station.Jtac, "Colt 1-1, ready for nine line", "2 tanks, 1 armored vehicle and 1 truck")
	r.Side1(station.Jtac, "Colt 1-1, no joy", "target bears 105, 15 miles")
	place := func(v geo.Vec) geo.Vec { return geo.Batumi.Local(r.E.F.Geo(v)) }
	target, last := place(r.E.Cas.Pos), place(r.E.LastPos)
	for _, n := range []string{"Kobuleti", "Kutaisi", "Batumi"} {
		f := geo.FieldNamed("Caucase", n)
		if r.E.SetField(f); f == nil || r.E.F != f {
			t.Fatal("airfield not changed: ", n)
		}
		if d := place(r.E.Cas.Pos).Sub(target).Len(); d > 1 {
			t.Errorf("%s: target moved by %.0f m", n, d)
		}
		if d := place(r.E.LastPos).Sub(last).Len(); d > 1 {
			t.Errorf("%s: last known position moved by %.0f m", n, d)
		}
		r.Side1(station.Jtac, "Colt 1-1, no joy", ", 15 miles")
		r.Side1(station.Jtac, "Colt 1-1, in hot", "cleared hot")
	}
}

func TestRange(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Side1(station.Range, "Range Control, Colt 1-1, request range entry", "no range is open")
	lat, lon := geo.Batumi.Geo(r.E.Tr.Own.Pos)
	r.E.Zones.NoFly = []model.NoFly{{Map: "Caucase", Name: "Alpha", Lat: lat, Lon: lon, Radius: 5, Range: true}}
	r.Side1(station.Range, "Colt 1-1, in hot", "continue dry")
	r.Side1(station.Range, "Colt 1-1, request range entry", "is yours")
	r.Side1(station.Range, "Colt 1-1, in hot", "cleared hot")
	o := r.E.Tr.Own
	r.Put("x", "Su-25", "", o.Pos.Add(geo.Vec{X: 3000, Y: 0}), 3000, 250, 0)
	r.Side1(station.Range, "Colt 1-1, rolling in hot", "abort, abort, abort")
	r.Side1(station.Range, "Colt 1-1, range work complete", "switches safe")
}

func TestAlertAndRescue(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.Side1(station.Awacs, "Magic, Colt 1-1, on alert five", "monitor this frequency")
	r.S.Scenario("bandits")
	r.Until(30, "décollage", r.Said("scramble, scramble, scramble"))
	r = simkit.NewRig(t, "far")
	r.Side1(station.Awacs, "Magic, Colt 1-1, vector to survivor", "no survivor")
	r.Side1(station.Awacs, "Magic, Colt 1-1, pilot down, I see a good chute", "survivor position marked")
	r.Run(60)
	r.Side1(station.Awacs, "Magic, Colt 1-1, vector to survivor", "survivor bears")
	r.Side1(station.Awacs, "Magic, Colt 1-1, survivor on board", "outstanding")
	r.Side1(station.Awacs, "Magic, Colt 1-1, vector to survivor", "no survivor")
	r.E.Regimes.SetXP(4312, false)
	r.Side1(station.Awacs, "Magic, Colt 1-1, parrot check", "parrot sweet, mode 3 4312")
	r.Side1(station.Awacs, "Magic, Colt 1-1, returning to base", "safe corridor direct Batumi")
}

func TestHelo(t *testing.T) {
	for _, typ := range []string{"UH-1H", "Brand new helo"} {
		r := simkit.NewRig(t, "parking")
		r.S.Own.Typ, r.S.Own.Heli = typ, true // a new mod: DCS knows, not Ogma
		r.Run(1)
		r.Hear("Batumi Tower, Colt 1-1, ready for departure")
		r.Want("cleared for takeoff from present position")
	}
	r := simkit.NewRig(t, "inbound")
	r.S.Own.Typ = "Mi-8MT"
	r.Run(1)
	r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.Want("proceed direct to the apron")
	r.S.Own.Pos = geo.Batumi.Parking.Add(geo.Vec{X: 2000, Y: 0})
	r.S.Own.Q = nil
	r.S.Own.Spd = 0
	r.Run(40)
	r.Hear("Colt 1-1, short final")
	r.Want("land on the apron at your own discretion")
}
