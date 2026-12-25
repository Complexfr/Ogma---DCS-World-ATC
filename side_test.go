package main

import (
	"strings"
	"testing"
	"time"
)

func (r *rig) side(svc, s string) {
	r.t.Helper()
	r.on(sideFreqs[r.e.F.Map][svc][0], s)
}

func TestSideFreqs(t *testing.T) {
	for m, l := range sideFreqs {
		for svc, fr := range l {
			for _, x := range fr {
				n := 0
				for _, y := range takenFreqs[m] {
					if y > x-0.05 && y < x+0.05 {
						n++
					}
				}
				if svc == svcGuard {
					n++ // réservée : aucune autre station dessus
				}
				if n != 1 {
					t.Errorf("%s %s %.3f prise %d fois", m, svc, x, n)
				}
			}
		}
	}
}

func TestAwacs(t *testing.T) {
	r := newRig(t, "far")
	r.side(svcAwacs, "Magic, Colt 1-1, checking in")
	r.want("Magic, radar contact, picture clean")
	r.side(svcAwacs, "Colt 1-1, bogey dope")
	r.want("clean")
	r.s.Scenario("bandits")
	r.run(3)
	r.side(svcAwacs, "Magic, Colt 1-1, bogey dope")
	r.want("group BRAA ")
	r.want("20 thousand, hot, hostile, 2 contacts, MiG-29")
	r.run(6)
	r.side(svcAwacs, "Colt 1-1, picture")
	r.want("2 groups, first group BRAA")
	r.run(6)
	r.side(svcAwacs, "Colt 1-1, request vector to home plate")
	r.want("Batumi bears")
	r.side(svcAwacs, "Colt 1-1, vector to tanker")
	r.want("no tanker on station")
	r.until(300, "alerte", r.said("threat, group BRAA"))
	r.e.Tr.SeesOthers = false
	r.side(svcAwacs, "Colt 1-1, picture")
	r.want("no picture available")
	// L'ATC reste en contact, indépendant.
	r.tuned("approach", "Batumi Approach, Colt 1-1, radio check")
	r.want("read you five")
}

func TestDeclare(t *testing.T) {
	r := newRig(t, "far")
	r.s.Scenario("bandits")
	r.run(3)
	r.side(svcAwacs, "Colt 1-1, declare")
	r.want("hostile, group BRAA")
	r.side(svcAwacs, "Colt 1-1, declare 180 for 60")
	r.want("clean")
}

func boatRig(t *testing.T) *rig {
	r := newRig(t, "far")
	r.s.Place("boat")
	r.run(5)
	return r
}

func TestCaseOne(t *testing.T) {
	r := boatRig(t)
	r.side(svcBoat, "Carrier Tower, Colt 1-1, inbound")
	r.want("contact Marshal")
	r.side(svcMarshal, "Marshal, Colt 1-1, inbound for recovery, angels 8, state 7.5")
	r.want("case one recovery, mother bears")
	r.want("hold overhead angels 2, report see you at 10")
	r.until(900, "10 milles", r.said("10 miles, contact Carrier Tower"))
	r.side(svcMarshal, "Colt 1-1, see you at ten")
	r.want("contact Carrier Tower")
	r.side(svcBoat, "Carrier Tower, Colt 1-1, overhead angels 2, state 6.0")
	r.want("signal Charlie")
	r.until(900, "balle", r.said("Paddles, call the ball"))
	r.side(svcBoat, "Colt 1-1, Hornet ball, 5.2")
	r.want("Paddles, roger ball, ")
	r.until(120, "appontage", r.said("good trap"))
	r.run(5)
	r.side(svcBoat, "Colt 1-1, ready for launch")
	r.want("report airborne")
}

func TestCaseThree(t *testing.T) {
	r := boatRig(t)
	r.side(svcMarshal, "Marshal, Colt 1-1, inbound, request case three")
	r.want("case three recovery, CV-1 approach, final bearing")
	r.want("21 miles, angels 6, expected approach time")
	r.run(8)
	r.side(svcMarshal, "Colt 1-1, established in marshal, angels 6")
	r.want("roger, angels 6")
	r.until(1500, "attente", func() bool { return r.e.Now().After(r.e.CV.Push) })
	r.side(svcMarshal, "Colt 1-1, commencing, state 6.1")
	r.want("contact Carrier Approach on")
	r.run(20)
	r.side(svcBoatApp, "Carrier Approach, Colt 1-1, platform")
	r.want("continue descent 1200 feet, fly heading")
	n := len(r.out)
	r.until(900, "trois quarts", r.said("call the ball"))
	all := strings.Join(r.out[n:], "\n")
	for _, w := range []string{"10 miles, ", "dirty up", "begin descent", "on course", "on glide path"} {
		if !strings.Contains(all, w) {
			t.Errorf("manque %q", w)
		}
	}
	r.side(svcBoatApp, "Colt 1-1, Hornet ball, 4.8")
	r.want("Paddles, roger ball")
	r.until(60, "appontage", r.said("good trap"))
}

func TestBolter(t *testing.T) {
	r := boatRig(t)
	r.side(svcMarshal, "Marshal, Colt 1-1, inbound, case three")
	r.e.CV.Phase, r.e.CV.said = cvApproach, 99
	r.until(1500, "balle", r.said("call the ball"))
	r.side(svcBoatApp, "Colt 1-1, bolter")
	r.want("bolter, climb 1200 feet")
	r.until(1500, "nouvelle balle", r.said("call the ball"))
}

func TestNightCase(t *testing.T) {
	r := boatRig(t)
	r.e.TOD, r.e.TODAt = 22*3600, r.e.Now()
	r.side(svcMarshal, "Marshal, Colt 1-1, inbound")
	r.want("case three recovery")
	if h := r.e.clock(r.e.Now().Add(time.Minute)); h.Minute() != 1 {
		t.Error(h)
	}
}

func TestNoCarrier(t *testing.T) {
	r := newRig(t, "far")
	if m := r.e.Receive(r.p, "Marshal, Colt 1-1, inbound", []float64{sideFreqs["Caucase"][svcMarshal][0]}); !strings.Contains(m, "aucun porte-avions") {
		t.Error(m)
	}
}

func TestAddressed(t *testing.T) {
	r := newRig(t, "far")
	for s, w := range map[string]string{
		"Magic, Colt 1-1, picture":                   svcAwacs,
		"Colt 1-1, bogey dope":                       svcAwacs,
		"Marshal, Colt 1-1, inbound":                 svcMarshal,
		"Carrier Tower, Colt 1-1, overhead":          svcBoat,
		"Batumi Tower, Colt 1-1, inbound":            "",
		"Colt 1-1, ready for departure":              "",
		"Colt 1-1, downwind runway 13":               "",
		"Batumi Approach, Colt 1-1, request vectors": "",
		"Tbilisi Radar, Colt 1-1, VFR":               "",
	} {
		if g := r.e.addressed(s); g != w {
			t.Errorf("%q : %q, attendu %q", s, g, w)
		}
	}
}

func TestShipExport(t *testing.T) {
	m := exportMsg{L: [][]any{{"1", "CVN_73", "Unit", 42.0, 40.0, 0.0, "Allies", 3.0, 90.0}, {"2", "Su-27", "", 42.0, 41.0, 5000.0, "Enemies", 1.0, 10.0}, {"3", "F-15C", "", 42.0, 41.0, 5000.0}}}
	l, s := m.objects()
	if len(l) != 2 || len(s) != 1 || s[0].Hdg != 90 || l[0].Side != "Enemies" {
		t.Error(l, s)
	}
	a := acmi{}
	a.line("a1,T=1|2|3|0|0|90,Type=Sea+Watercraft+AircraftCarrier,Name=CVN-73,Coalition=Enemies,Heading=90")
	if _, s := a.objects(); len(s) != 1 || s[0].Hdg != 90 || !reCarrier.MatchString(s[0].Type) {
		t.Error(s)
	}
}
