package main

import "testing"

func (r *rig) side1(svc, text, want string) {
	r.t.Helper()
	r.last = ""
	r.e.HearSide(svc, text)
	r.want(want)
}

func TestJtac(t *testing.T) {
	r := newRig(t, "far")
	r.side1(svcJtac, "Warrior, Colt 1-1, checking in, 2 by GBU-12", "no target within 40 miles")
	r.s.Scenario("targets")
	r.run(2)
	r.side1(svcJtac, "Warrior, Colt 1-1, on station", "say when ready for 9 line")
	r.side1(svcJtac, "Colt 1-1, ready for nine line", "2 tanks, 1 armored vehicle and 1 truck")
	r.want("friendlies south 2")
	r.side1(svcJtac, "Colt 1-1, in hot", "cleared hot")
	r.run(14)
	r.side1(svcJtac, "Colt 1-1, off safe", "good effect")
	r.side1(svcJtac, "Colt 1-1, checking out", "good day")
}

func TestRange(t *testing.T) {
	r := newRig(t, "far")
	r.side1(svcRange, "Range Control, Colt 1-1, request range entry", "no range is open")
	lat, lon := batumi.Geo(r.e.Tr.Own.Pos)
	r.e.NoFly = []NoFly{{Map: "Caucase", Name: "Alpha", Lat: lat, Lon: lon, Radius: 5, Range: true}}
	r.side1(svcRange, "Colt 1-1, in hot", "continue dry")
	r.side1(svcRange, "Colt 1-1, request range entry", "is yours")
	r.side1(svcRange, "Colt 1-1, in hot", "cleared hot")
	o := r.e.Tr.Own
	r.put("x", "Su-25", "", o.Pos.Add(Vec{3000, 0}), 3000, 250, 0)
	r.side1(svcRange, "Colt 1-1, rolling in hot", "abort, abort, abort")
	r.side1(svcRange, "Colt 1-1, range work complete", "switches safe")
}

func TestAlertAndRescue(t *testing.T) {
	r := newRig(t, "parking")
	r.side1(svcAwacs, "Magic, Colt 1-1, on alert five", "monitor this frequency")
	r.s.Scenario("bandits")
	r.until(30, "décollage", r.said("scramble, scramble, scramble"))
	r = newRig(t, "far")
	r.side1(svcAwacs, "Magic, Colt 1-1, vector to survivor", "no survivor")
	r.side1(svcAwacs, "Magic, Colt 1-1, pilot down, I see a good chute", "survivor position marked")
	r.run(60)
	r.side1(svcAwacs, "Magic, Colt 1-1, vector to survivor", "survivor bears")
	r.side1(svcAwacs, "Magic, Colt 1-1, survivor on board", "outstanding")
	r.side1(svcAwacs, "Magic, Colt 1-1, vector to survivor", "no survivor")
	r.e.SetXP(4312, false)
	r.side1(svcAwacs, "Magic, Colt 1-1, parrot check", "parrot sweet, mode 3 4312")
	r.side1(svcAwacs, "Magic, Colt 1-1, returning to base", "safe corridor direct Batumi")
}

func TestHelo(t *testing.T) {
	r := newRig(t, "parking")
	r.s.Own.typ = "UH-1H"
	r.run(1)
	r.hear("Batumi Tower, Colt 1-1, ready for departure")
	r.want("cleared for takeoff from present position")
	r = newRig(t, "inbound")
	r.s.Own.typ = "Mi-8MT"
	r.run(1)
	r.hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.want("proceed direct to the apron")
	r.s.Own.pos = batumi.Parking.Add(Vec{2000, 0})
	r.s.Own.q = nil
	r.s.Own.spd = 0
	r.run(40)
	r.hear("Colt 1-1, short final")
	r.want("land on the apron at your own discretion")
}
