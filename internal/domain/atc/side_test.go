package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

func TestAwacs(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Side(station.Awacs, "Magic, Colt 1-1, checking in")
	r.Want("Magic, radar contact, picture clean")
	r.Side(station.Awacs, "Colt 1-1, bogey dope")
	r.Want("clean")
	r.S.Scenario("bandits")
	r.Run(3)
	r.Side(station.Awacs, "Magic, Colt 1-1, bogey dope")
	r.Want("group BRAA ")
	r.Want("20 thousand, hot, hostile, 2 contacts, MiG-29")
	r.Run(6)
	r.Side(station.Awacs, "Colt 1-1, picture")
	r.Want("2 groups, first group BRAA")
	r.Run(6)
	r.Side(station.Awacs, "Colt 1-1, request vector to home plate")
	r.Want("Batumi bears")
	r.Side(station.Awacs, "Colt 1-1, vector to tanker")
	r.Want("no tanker on station")
	r.Until(300, "alerte", r.Said("threat, group BRAA"))
	r.E.Tr.SeesOthers = false
	r.Side(station.Awacs, "Colt 1-1, picture")
	r.Want("no picture available")
	// ATC stays in contact, independently.
	r.Tuned("approach", "Batumi Approach, Colt 1-1, radio check")
	r.Want("read you five")
}

func TestDeclare(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.S.Scenario("bandits")
	r.Run(3)
	r.Side(station.Awacs, "Colt 1-1, declare")
	r.Want("hostile, group BRAA")
	r.Side(station.Awacs, "Colt 1-1, declare 180 for 60")
	r.Want("clean")
}

func boatRig(t *testing.T) *simkit.Rig {
	r := simkit.NewRig(t, "far")
	r.S.Place("boat")
	r.Run(5)
	return r
}

func TestCaseOne(t *testing.T) {
	r := boatRig(t)
	r.Side(station.Boat, "Carrier Tower, Colt 1-1, inbound")
	r.Want("contact Marshal")
	r.Side(station.Marshal, "Marshal, Colt 1-1, inbound for recovery, angels 8, state 7.5")
	r.Want("case one recovery, mother bears")
	r.Want("hold overhead angels 2, report see you at 10")
	r.Until(900, "10 milles", r.Said("10 miles, contact Carrier Tower"))
	r.Side(station.Marshal, "Colt 1-1, see you at ten")
	r.Want("contact Carrier Tower")
	r.Side(station.Boat, "Carrier Tower, Colt 1-1, overhead angels 2, state 6.0")
	r.Want("signal Charlie")
	r.Until(900, "balle", r.Said("Paddles, call the ball"))
	r.Side(station.Boat, "Colt 1-1, Hornet ball, 5.2")
	r.Want("Paddles, roger ball, ")
	r.Until(120, "appontage", r.Said("good trap"))
	r.Run(5)
	r.Side(station.Boat, "Colt 1-1, ready for launch")
	r.Want("report airborne")
}

func TestCaseThree(t *testing.T) {
	r := boatRig(t)
	r.Side(station.Marshal, "Marshal, Colt 1-1, inbound, request case three")
	r.Want("case three recovery, CV-1 approach, final bearing")
	r.Want("21 miles, angels 6, expected approach time")
	r.Run(8)
	r.Side(station.Marshal, "Colt 1-1, established in marshal, angels 6")
	r.Want("roger, angels 6")
	r.Until(1500, "attente", func() bool { return r.E.Now().After(r.E.CV.Push) })
	r.Side(station.Marshal, "Colt 1-1, commencing, state 6.1")
	r.Want("contact Carrier Approach on")
	r.Run(20)
	r.Side(station.BoatApp, "Carrier Approach, Colt 1-1, platform")
	r.Want("continue descent 1200 feet, fly heading")
	n := len(r.Out)
	r.Until(900, "trois quarts", r.Said("call the ball"))
	all := strings.Join(r.Out[n:], "\n")
	for _, w := range []string{"10 miles, ", "dirty up", "begin descent", "on course", "on glide path"} {
		if !strings.Contains(all, w) {
			t.Errorf("missing %q", w)
		}
	}
	r.Side(station.BoatApp, "Colt 1-1, Hornet ball, 4.8")
	r.Want("Paddles, roger ball")
	r.Until(60, "appontage", r.Said("good trap"))
}

func TestBolter(t *testing.T) {
	r := boatRig(t)
	r.Side(station.Marshal, "Marshal, Colt 1-1, inbound, case three")
	r.E.CV.Phase, r.E.CV.Said = carrier.CvApproach, 99
	r.Until(1500, "balle", r.Said("call the ball"))
	r.Side(station.BoatApp, "Colt 1-1, bolter")
	r.Want("bolter, climb 1200 feet")
	r.Until(1500, "nouvelle balle", r.Said("call the ball"))
}

func TestNightCase(t *testing.T) {
	r := boatRig(t)
	r.E.TOD, r.E.TODAt = 22*3600, r.E.Now()
	r.Side(station.Marshal, "Marshal, Colt 1-1, inbound")
	r.Want("case three recovery")
	if h := r.E.Clock(r.E.Now().Add(time.Minute)); h.Minute() != 1 {
		t.Error(h)
	}
}

func TestNoCarrier(t *testing.T) {
	r := simkit.NewRig(t, "far")
	if m := r.E.Receive(r.P, "Marshal, Colt 1-1, inbound", []float64{geo.SideFreqs["Caucase"][station.Marshal][0]}); !strings.Contains(m, "aucun porte-avions") {
		t.Error(m)
	}
}

func TestAddressed(t *testing.T) {
	r := simkit.NewRig(t, "far")
	for s, w := range map[string]string{
		"Magic, Colt 1-1, picture":                   station.Awacs,
		"Colt 1-1, bogey dope":                       station.Awacs,
		"Marshal, Colt 1-1, inbound":                 station.Marshal,
		"Carrier Tower, Colt 1-1, overhead":          station.Boat,
		"Batumi Tower, Colt 1-1, inbound":            "",
		"Colt 1-1, ready for departure":              "",
		"Colt 1-1, downwind runway 13":               "",
		"Batumi Approach, Colt 1-1, request vectors": "",
		"Tbilisi Radar, Colt 1-1, VFR":               "",
	} {
		if g := r.E.Addressed(s); g != w {
			t.Errorf("%q: %q, want %q", s, g, w)
		}
	}
}
