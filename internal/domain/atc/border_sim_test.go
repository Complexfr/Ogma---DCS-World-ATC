package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// transit puts the pilot on a straight line between two places of the Caucasus, far from any
// border, talking to a civil controller.
func transit(t *testing.T, from, to *geo.Airfield, alt, kt float64) *simkit.Rig {
	r := simkit.NewRig(t, "far")
	a, b := geo.Batumi.Local(from.Lat, from.Lon), geo.Batumi.Local(to.Lat, to.Lon)
	o := r.S.Own
	o.Pos, o.Alt, o.Spd, o.Hdg = a, alt, kt, b.Sub(a).Hdg()
	o.Q = []sim.Wp{{P: b.Add(b.Sub(a)), Alt: alt, Spd: kt}}
	r.E.Tr.Own = nil
	r.Run(4)
	return r
}

func zoneNow(r *simkit.Rig) *geo.Zone {
	lat, lon := r.E.F.Geo(r.E.Tr.Own.Pos)
	return geo.CountryAt(r.E.F.Map, lat, lon)
}

func field(t *testing.T, name string) *geo.Airfield {
	f := geo.FieldNamed("Caucase", name)
	if f == nil {
		t.Fatal(name)
	}
	return f
}

// call speaks on the first frequency of a zone, whatever the nearest airfield.
func call(r *simkit.Rig, z *geo.Zone, svc, text string) {
	r.T.Helper()
	r.Last = ""
	if m := r.E.Receive(r.P, text, z.Freqs(svc)[:1]); m != "" {
		r.T.Errorf("%q: %s", text, m)
	}
	r.P = r.E.Pilot("own", "Colt 1-1")
}

func TestBorderAnnouncedBefore(t *testing.T) {
	r := transit(t, field(t, "Kutaisi"), field(t, "Nalchik"), 20000, 420)
	georgia := zoneNow(r)
	call(r, georgia, station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	r.Want("civil V F R")
	r.Until(900, "change of zone", r.Said("leaving Tbilisi Radar airspace in "))
	if zoneNow(r) != georgia {
		t.Error("announced after the border")
	}
	r.Want("contact Rostov Control on ")
	if r.E.Station(r.P, r.P.Svc) != "Tbilisi Radar" {
		t.Error("the call must come from the controller being left, on their frequency")
	}
	if n, f := r.E.NextStation(r.P); n != "Rostov Control" || f == "" {
		t.Error("next station:", n, f)
	}
	r.Run(3)
	call(r, georgia, station.Civil, "contact Rostov Control, Colt 1-1") // read back before changing
	if r.Last != "" {
		t.Errorf("read back answered: %q", r.Last)
	}
	r.Run(5)
	russia := r.P.Next
	call(r, russia, station.Civil, "Rostov Control, Colt 1-1, with you")
	r.Want("Rostov Control, ")
	r.Want("civil V F R")
	again := r.Said("airspace")
	r.Run(240)
	if again() || r.P.Zone != russia {
		t.Error("sent elsewhere after the change:", r.Last)
	}
}

func TestBorderReminder(t *testing.T) {
	r := transit(t, field(t, "Kutaisi"), field(t, "Nalchik"), 20000, 420)
	georgia := zoneNow(r)
	call(r, georgia, station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	r.Until(900, "change of zone", r.Said("leaving Tbilisi Radar airspace in "))
	r.Until(600, "reminder after the border", r.Said("leaving Tbilisi Radar airspace, contact Rostov Control"))
	if zoneNow(r) == georgia {
		t.Error("the reminder is for a flight that has crossed")
	}
}

func TestNoBorderCall(t *testing.T) {
	r := transit(t, field(t, "Batumi"), field(t, "Tbilisi"), 18000, 350)
	call(r, zoneNow(r), station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	said := r.Said("airspace")
	r.Run(600)
	if said() {
		t.Error("change of zone announced inside the country")
	}
}

func TestInformation(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.S.Own.Alt = 5000
	r.Tuned("approach", "Batumi Approach, Colt 1-1, request flight information service")
	r.Want("contact Tbilisi Information on ")
	r.Run(5)
	r.Route(station.Info, "Tbilisi Information, Colt 1-1, F-16, from Batumi to Kutaisi, 5000 feet")
	r.Want("Tbilisi Information, ")
	r.Want("flight information service, ")
	r.Want("report leaving the frequency")
	if strings.Contains(r.Last, "cleared") || strings.Contains(r.Last, "ident") || strings.Contains(r.Last, "aircraft in the zone") {
		t.Errorf("more than information: %q", r.Last)
	}
	r.Run(5)
	r.Route(station.Info, "Colt 1-1, any traffic")
	r.Want("no reported traffic")

	// An aircraft that is no danger: nothing is said until the pilot asks.
	o := r.E.Tr.Own
	r.S.Npc("F-16C_50", o.Pos.Add(geo.DirVec(o.Trk+90).Mul(9*geo.Nm)), o.AltFt+2500, 300, sim.Wp{P: o.Pos.Add(geo.DirVec(o.Trk + 90).Mul(200 * geo.Nm)), Alt: o.AltFt + 2500, Spd: 300})
	said := r.Said("traffic")
	r.Run(20)
	if said() {
		t.Error("traffic reported without a conflict")
	}
	r.Route(station.Info, "Colt 1-1, request traffic information")
	r.Want("traffic ")
	r.Want(" miles, ")
	r.Want("above, ")
	r.Run(5)
	r.Route(station.Info, "Colt 1-1, request climb 9000 feet")
	r.Want("at your discretion, flight information service only")
	r.Run(5)
	r.Route(station.Info, "Colt 1-1, leaving frequency, good day")
	r.Want("flight information service terminated, ")
	if r.P.Phase != model.PhLeft {
		t.Error("phase", r.P.Phase)
	}
}

func TestLongFirstCall(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Route(station.Civil, "Tbilisi Radar, Colt 1-1, VFR from Batumi to Kutaisi, 5000 feet")
	r.Want("civil V F R")
}

func TestInformationConflict(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Route(station.Info, "Tbilisi Information, Colt 1-1, VFR")
	r.Run(8)
	o := r.E.Tr.Own
	r.S.Npc("F-16C_50", o.Pos.Add(geo.DirVec(o.Trk).Mul(8*geo.Nm)), o.AltFt, 300, sim.Wp{P: o.Pos, Alt: o.AltFt, Spd: 300})
	r.Until(90, "conflict", r.Said("traffic "))
	for _, s := range r.Out {
		if strings.Contains(s, "immediately") {
			t.Errorf("flight information gives no order: %q", s)
		}
	}
}

func TestInformationToControl(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Route(station.Info, "Tbilisi Information, Colt 1-1, with you")
	r.Want("flight information service")
	r.Run(5)
	r.Route(station.Info, "Colt 1-1, request IFR to Kutaisi")
	r.Want("contact Tbilisi Radar on ")
	r.Run(5)
	r.Route(station.Civil, "Tbilisi Radar, Colt 1-1, with you")
	r.Want("civil I F R, cleared direct Kutaisi")

	r = simkit.NewRig(t, "far")
	r.Route(station.Info, "Tbilisi Information, Colt 1-1, with you")
	r.Run(5)
	r.Route(station.Info, "Colt 1-1, inbound Batumi for landing")
	r.Want("contact Batumi Approach")
}

func TestInformationAcrossBorder(t *testing.T) {
	r := transit(t, field(t, "Kutaisi"), field(t, "Nalchik"), 18000, 420)
	call(r, zoneNow(r), station.Info, "Tbilisi Information, Colt 1-1, VFR")
	r.Want("flight information service")
	r.Until(900, "change of zone", r.Said("leaving Tbilisi Information airspace in "))
	r.Want("contact Rostov Information on ")
	r.Run(5)
	call(r, r.P.Next, station.Info, "Rostov Information, Colt 1-1, with you")
	r.Want("Rostov Information, ")
	r.Want("flight information service, ")
}

// draw puts a sector in service 40 nautical miles ahead of the pilot.
func draw(r *simkit.Rig, kind, name string, freq float64, floor, ceiling int) *geo.Sector {
	o := r.E.Tr.Own
	lat, lon := r.E.F.Geo(o.Pos.Add(geo.DirVec(o.Trk).Mul(40 * geo.Nm)))
	s := &geo.Sector{Map: r.E.F.Map, Name: name, Kind: kind, Pts: [][2]float64{{lat, lon}}, Radius: 15, Floor: floor, Ceiling: ceiling}
	if freq > 0 {
		s.Freqs = []float64{freq}
	}
	if err := s.Check(); err != nil {
		r.T.Fatal(err)
	}
	geo.UseSectors([]*geo.Sector{s})
	r.T.Cleanup(func() { geo.UseSectors(nil) })
	return s
}

func TestSector(t *testing.T) {
	r := transit(t, field(t, "Batumi"), field(t, "Tbilisi"), 18000, 420)
	s := draw(r, station.Military, "Marville", 251.3, 10000, 25000)
	georgia := zoneNow(r)
	call(r, georgia, station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	r.Until(400, "entry", r.Said("entering Marville Military airspace in "))
	r.Want("contact Marville Military on 251.3")
	r.Run(5)
	call(r, s.Zone, station.Military, "Marville Military, Colt 1-1, with you")
	r.Want("Marville Military, ")
	r.Want("V F R")
	r.Until(600, "exit", r.Said("leaving Marville Military airspace in "))
	r.Want("contact Tbilisi Radar on ")
	r.Run(5)
	call(r, georgia, station.Civil, "Tbilisi Radar, Colt 1-1, with you")
	r.Want("civil V F R")
}

func TestSectorAltitudes(t *testing.T) {
	r := transit(t, field(t, "Batumi"), field(t, "Tbilisi"), 18000, 420)
	draw(r, station.Civil, "Marville", 127.5, 0, 9000)
	call(r, zoneNow(r), station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	said := r.Said("Marville")
	r.Run(500)
	if said() {
		t.Error("sent to a sector that ends below the flight")
	}
}

func TestSectorOtherService(t *testing.T) {
	r := transit(t, field(t, "Batumi"), field(t, "Tbilisi"), 18000, 420)
	s := draw(r, station.Info, "Marville", 127.5, 0, 0)
	r.Run(240) // inside
	call(r, s.Zone, station.Info, "Marville Information, Colt 1-1, VFR")
	r.Want("flight information service")
	r.Run(5)
	call(r, s.Zone, station.Info, "Colt 1-1, request IFR to Tbilisi")
	r.Want("contact Tbilisi Radar on ")
	r.Run(5)
	call(r, r.P.Next, station.Civil, "Tbilisi Radar, Colt 1-1, with you")
	r.Want("civil I F R")
	said := r.Said("Marville")
	r.Run(60)
	if said() {
		t.Error("sent back to the service they left on purpose")
	}
}

func TestSectorProhibited(t *testing.T) {
	r := transit(t, field(t, "Batumi"), field(t, "Tbilisi"), 18000, 420)
	draw(r, geo.Prohibited, "Marville", 0, 10000, 30000)
	r.Until(400, "warning", r.Said("restricted area Marville ahead"))

	r = transit(t, field(t, "Batumi"), field(t, "Tbilisi"), 18000, 420)
	draw(r, geo.Prohibited, "Marville", 0, 22000, 30000)
	said := r.Said("Marville")
	r.Run(500)
	if said() {
		t.Error("warned of an area that starts above the flight")
	}
}

func TestBorderLookAhead(t *testing.T) {
	if config.Enroute.BorderAhead < config.Enroute.BorderHeld.Seconds()*2 {
		t.Error("the border would be announced too late")
	}
}

func TestSelfAnnounceAsked(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Route(station.Civil, "Tbilisi Radar, Colt 1-1, VFR")
	r.Run(5)
	r.Route(station.Civil, "Colt 1-1, say self-announce frequency")
	r.Want("self-announce frequency 235.05")
}
