package main

import (
	"strings"
	"testing"
	"time"
)

func TestReadbackText(t *testing.T) {
	for in, want := range map[string]string{
		"taxi to holding point Delta, runway 31, QNH 1013, contact Batumi Tower on 131.0": "taxi to holding point Delta, runway 31, QNH 1013, Batumi Tower on 131.0",
		"runway 31, wind calm, cleared for takeoff":                                       "runway 31, cleared for takeoff",
		"turn left heading 250, descend 3000 feet":                                        "turn left heading 250, descend 3000 feet",
		"squawk 4321 ident":           "squawk 4321 ident",
		"good day, pass your message": "",
	} {
		if g := readbackText(in); g != want {
			t.Errorf("%q : %q", in, g)
		}
	}
}

func TestGrade(t *testing.T) {
	e := newEngine(batumi)
	p := e.Pilot("own", "Colt 1-1")
	p.greeted = true
	var g Grade
	e.Grade = func(_ *Pilot, x Grade) { g = x }
	try := func(text string, score int, key string) {
		t.Helper()
		e.Hear(p, text)
		if g.Score != score || key != "" && !strings.Contains(strings.Join(g.Keys, " "), key) {
			t.Errorf("%q : %+v", text, g)
		}
	}
	try("Batumi Ground, Colt 1-1, request taxi", 10, "")
	try("Colt 1-1", 6, "collationnement")
	p.lastKind = ""
	try("please can I taxi", 5, "indicatif")
	p.last, p.lastKind, p.lastAt = "turn left heading 250, descend 3000 feet", "vector", time.Now()
	try("left heading two five zero, descend three thousand, Colt 1-1", 10, "")
}

// A student who only says the prompted phrase must complete a full flight.
func TestSchoolFlight(t *testing.T) {
	for _, place := range []string{"parking", "inbound", "far"} {
		now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
		e := newEngine(batumi)
		e.Now = func() time.Time { return now }
		e.WindOK, e.WindDir, e.WindKt, e.QNH = true, 300, 6, 1013
		s := newSim(batumi)
		s.Place(place)
		p := e.Pilot("own", "Colt 1-1")
		p.Names = []string{"Colt 1-1"}
		var sum, n int
		var log []string
		e.Out = func(_ *Pilot, x string) {
			log = append(log, "ATC "+x)
			if strings.Contains(x, "say again") || strings.Contains(x, "did not understand") || strings.Contains(x, "negative") || strings.Contains(x, "you appear") {
				t.Errorf("%s : %s\n%s", place, x, strings.Join(log[max(0, len(log)-4):], "\n"))
			}
		}
		e.Grade = func(_ *Pilot, g Grade) {
			sum += g.Score
			n++
			if g.Score < 8 {
				t.Errorf("%s : %+v %s", place, g, log[len(log)-1])
			}
		}
		why, done := "", false
		wait := now
		for i := 0; i < 4*60*40 && !done; i++ {
			now = now.Add(250 * time.Millisecond)
			p = e.Pilots["own"]
			s.Step(0.25, p)
			s.Feed(e, now)
			if i%4 != 0 {
				continue
			}
			e.Tick()
			h := e.Hint(p)
			if o := e.Tr.Own; o != nil && !p.due(now) { // everything in its own time
				leg, d := o.Leg(e.F, p.Rwy)
				ok := true
				switch {
				case strings.Contains(h.Say, "downwind"):
					ok = leg == "downwind"
				case strings.Contains(h.Say, "final"):
					ok = leg == "final" && d < 3.2*nm
				case strings.Contains(h.Say, "base"):
					ok = leg == "base"
				case strings.Contains(h.Say, "point ") && p.via != "":
					ok = o.Pos.Sub(e.F.Point(p.via).Pos).Len() < 2*nm
				}
				if !ok {
					continue
				}
			}
			if h.Say != "" && (h.Why != why || p.due(now)) && now.Sub(wait) > 6*time.Second && now.Sub(p.lastAt) > 4*time.Second {
				why, wait = h.Why, now
				log = append(log, "MOI "+h.Say)
				e.Hear(p, h.Say)
				done = strings.Contains(h.Say, "vacated") && place != "parking" || strings.Contains(h.Say, "leaving")
			}
		}
		t.Logf("%s: %d messages, average %.1f\n%s", place, n, float64(sum)/float64(max(n, 1)), strings.Join(log, "\n"))
		if !done {
			t.Errorf("%s: flight not completed", place)
		}
	}
}

func TestAtis(t *testing.T) {
	e := newEngine(batumi)
	e.WindOK, e.WindDir, e.WindKt, e.QNH = true, 300, 6, 1013
	l, s := e.atis()
	if !strings.Contains(s, "Batumi information "+l+". Landing runway 13") || !strings.Contains(s, "QNH 1013") {
		t.Fatal(s)
	}
	t.Log(s)
	e.QNH = 1013.2
	if x, _ := e.atis(); x != l {
		t.Fatal("letter changed for no reason")
	}
	e.QNH = 1009
	x, _ := e.atis()
	if x == l {
		t.Fatal("letter unchanged")
	}
	p := e.Pilot("own", "Colt 1-1")
	var out string
	e.Out = func(_ *Pilot, s string) { out = s }
	e.Hear(p, "Batumi Ground, Colt 1-1, request taxi, information "+l)
	if !strings.Contains(out, "information "+x+" is now current") || !strings.Contains(out, "taxi to") {
		t.Fatal(out)
	}
	p.greeted = false
	e.Hear(p, "Batumi Ground, Colt 1-1, with information "+x+", request taxi")
	if !strings.Contains(out, "information "+x+" correct") {
		t.Fatal(out)
	}
}

func TestAtisFreqs(t *testing.T) {
	for _, f := range fields {
		for _, x := range f.AtisFreqs() {
			for _, svc := range []string{svcTower, svcGround, svcApproach} {
				for _, y := range f.Freqs(svc) {
					if x-y < 0.05 && y-x < 0.05 {
						t.Errorf("%s: ATIS %.3f = %s", f.Name, x, svc)
					}
				}
			}
		}
	}
}

func TestDebrief(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.RealFreq = false
	a.hear("Batumi Ground, Colt 1-1, request taxi", "")
	a.hear("okay", "")
	v := a.flights("").(map[string]any)["flights"].([]Flight)
	if len(v) != 1 || v[0].Said != 2 || v[0].Score == 0 || v[0].Faults["indicatif"] != 1 {
		t.Fatalf("%+v", v)
	}
	if f := a.flights(v[0].ID).(map[string]any)["flights"].([]Flight)[0]; len(f.Lines) != 3 || f.Lines[0].Grade == nil {
		t.Fatalf("%+v", f)
	}
}
