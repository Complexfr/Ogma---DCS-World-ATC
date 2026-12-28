package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

type slotSeat struct {
	e   *Engine
	p   *Pilot
	out string
}

func slotSeats(now *time.Time, names ...string) (l []*slotSeat) {
	var all []*Engine
	for _, n := range names {
		x := &slotSeat{e: newEngine(batumi)}
		x.e.Now = func() time.Time { return *now }
		x.e.Out = func(_ *Pilot, s string) { x.out = s }
		x.e.TOD, x.e.TODAt, x.e.Slots = 14*3600+1800, *now, true
		x.p = x.e.Pilot("own", n)
		l, all = append(l, x), append(all, x.e)
	}
	for _, x := range l {
		x.e.Peers = all
	}
	return
}

func slotPut(l []*slotSeat, i int, now time.Time, v Vec, agl float64) {
	lat, lon := batumi.Geo(v)
	o := Obs{ID: fmt.Sprint("x", i), Pilot: l[i].p.Callsign, Type: "FA-18C_hornet", Lat: lat, Lon: lon, AltM: 10 + agl, AGLm: agl}
	for j, x := range l {
		if i == j {
			x.e.Tr.SetOwn(o, now)
		} else {
			x.e.Tr.Put(o, now)
		}
	}
}

func (x *slotSeat) ask(t *testing.T, say string, want ...string) {
	t.Helper()
	x.out = ""
	x.e.Hear(x.p, "Batumi Tower, "+x.p.Callsign+", "+say)
	t.Log(say, "=>", x.out)
	for _, w := range want {
		if ok, _ := regexp.MatchString(w, x.out); !ok {
			t.Errorf("%q : %q, attendu %q", say, x.out, w)
		}
	}
	toFrench(x.out, x.p.Callsign, func(s string) { t.Errorf("sans français : %q", s) })
}

func TestSlots(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	l := slotSeats(&now, "Viper 1-1", "Colt 1-1", "Uzi 1-1")
	a, b, c := l[0], l[1], l[2]
	rwy := batumi.DepCalm
	park := func() {
		for i := range l {
			for range 3 {
				now = now.Add(time.Second)
				for j := range l {
					slotPut(l, j, now, batumi.Parking.Add(Vec{0, 40 * float64(j)}), 1)
				}
			}
			_ = i
		}
	}
	park()
	a.ask(t, "request start-up", "start-up approved")
	if strings.Contains(a.out, "slot") {
		t.Fatal("seul : pas de créneau")
	}
	b.ask(t, "request start-up", `slot 1441, time check 1430`)
	now = now.Add(4 * time.Second)
	b.ask(t, "start-up approved, slot 1441, Colt 1-1")
	if b.out != "" {
		t.Errorf("collationnement : %q", b.out)
	}
	c.ask(t, "request start-up", `slot 1443`)
	c.ask(t, "say my slot", `slot 1443, time check 1430`)
	c.ask(t, "unable slot, request new slot", `revised slot 1448`)
	c.ask(t, "what is my slot time", `slot 1448`)
	a.ask(t, "request taxi", `slot 1436`)
	b.ask(t, "request taxi", "taxi to")
	if strings.Contains(b.out, "slot") {
		t.Errorf("créneau répété : %q", b.out)
	}
	// Prêts ensemble, piste prise : le créneau le plus proche passe d'abord.
	hold := batumi.HoldPos(rwy)
	put := func() {
		now = now.Add(time.Second)
		slotPut(l, 0, now, hold, 1)
		slotPut(l, 1, now, hold.Add(Vec{0, 60}), 1)
	}
	for range 8 {
		put()
	}
	a.p.Phase, a.p.Pending = phHold, "takeoff"
	b.ask(t, "ready for departure", "hold short runway .* departing first")
	for range 12 {
		put()
		a.e.Tick()
		b.e.Tick()
	}
	if a.p.Phase != phLineup || b.p.Phase != phHold {
		t.Errorf("ordre : %s / %s", a.p.Phase, b.p.Phase)
	}
	// Bien plus tard : le créneau perdu est remplacé au roulage.
	now = now.Add(25 * time.Minute)
	b.p.Phase = phNew
	a.p.Phase = phTaxi
	park()
	b.ask(t, "request taxi", `slot \d{4}`)
}

func TestSlotsOff(t *testing.T) {
	now := time.Now()
	l := slotSeats(&now, "Viper 1-1", "Colt 1-1")
	for i := range l {
		l[i].e.Slots = false
		slotPut(l, i, now, batumi.Parking, 1)
	}
	l[0].ask(t, "request start-up")
	l[1].ask(t, "request start-up")
	if strings.Contains(l[0].out+l[1].out, "slot") {
		t.Fatal("créneau malgré le réglage")
	}
	l[1].ask(t, "request slot", "no slot required")
}

func TestSlotsArrival(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	l := slotSeats(&now, "Viper 1-1", "Colt 1-1")
	step := func(n int) {
		for range n {
			now = now.Add(time.Second)
			for i := range l {
				slotPut(l, i, now, batumi.Center().Add(Vec{-38000 - 300*float64(i) + 150*now.Sub(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)).Seconds(), 3000 * float64(i)}), 900)
			}
		}
	}
	step(5)
	l[0].ask(t, "20 miles west, inbound for landing", "runway")
	l[1].ask(t, "20 miles west, inbound for landing", "runway")
	l[0].out, l[1].out = "", ""
	var got [2]string
	for range 20 {
		step(1)
		for i, x := range l {
			x.e.Tick()
			if strings.Contains(x.out, "expect approach at") {
				got[i] = x.out
				x.out = ""
			}
		}
	}
	t.Log(got)
	re := regexp.MustCompile(`expect approach at (\d{4}), time check 1430`)
	x, y := re.FindStringSubmatch(got[0]), re.FindStringSubmatch(got[1])
	if x == nil || y == nil || x[1] == y[1] || !strings.Contains(got[1], "delay") {
		t.Fatal("heures d'arrivée")
	}
	toFrench(got[1], "Colt 1-1", func(s string) { t.Errorf("sans français : %q", s) })
	l[1].ask(t, "say expected approach time", "expect approach at")
}

func TestSlotsFrench(t *testing.T) {
	for in, want := range map[string]string{"quel est mon créneau": "slot", "je demande un nouveau créneau": "new slot", "créneau manqué": "new slot"} {
		q := parse(fromFrench("Batoumi Tour, Viper 1-1, "+in), "Viper 1-1", nil, batumi)
		if q.Intent != "slotq" || !strings.Contains(q.Norm, want) {
			t.Errorf("%q : %s, %q", in, q.Intent, q.Norm)
		}
	}
}
