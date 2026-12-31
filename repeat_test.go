package main

import (
	"strings"
	"testing"
)

// A correct readback gets no reply (feedback from the 27/12 flight).
func TestReadbackSilence(t *testing.T) {
	const real = "Taxing holding point brother, and with zero nine news Queen H uh one zero one three will contact Seneca Tower on one two three decimal zero. When ready, call twenty one."
	for _, x := range []string{
		real,
		"Taxi to holding point November runway 27, QNH 1015, will contact tower on 131.0 when ready, Colt 1-1",
		"Taxi holding point November runway 27, contact tower when ready, Colt 1-1",
		"Holding point November, runway two seven, one zero one five, tower one three one decimal zero when ready, Colt 1-1",
		"Runway two seven, holding point November, Colt 1-1",
		"Taxi November 27, will call you ready, Colt 1-1",
		"Wilco, will report ready for departure, Colt 1-1",
		"Taxiing to holding point November runway 27, Colt 1-1",
		"Copied, Colt 1-1",
	} {
		r := newRig(t, "parking")
		r.p.Svc = svcGround
		r.hear("Batumi Ground, Colt 1-1, request taxi")
		if !strings.Contains(r.last, "taxi to") {
			t.Fatal(r.last)
		}
		if !strings.Contains(r.last, "runway 27") { // the runway depends on the simulated wind
			x = strings.NewReplacer("27", r.p.Rwy, "two seven", strings.Join(strings.Split(r.p.Rwy, ""), " "), "zero nine", strings.Join(strings.Split(r.p.Rwy, ""), " ")).Replace(x)
		}
		r.run(8)
		r.hear(x)
		if r.last != "" {
			t.Errorf("%q\n  -> %q", x, r.last)
		}
	}
	// What always deserves a reply.
	for x, want := range map[string]string{
		"Taxi to holding point runway 09, will contact tower when ready, Colt 1-1": "negative",
		"Say again, Colt 1-1":              "taxi to",
		"Colt 1-1, ready for departure":    "",
		"Batumi Ground, request QNH, Colt": "QNH",
	} {
		r := newRig(t, "parking")
		r.p.Svc = svcGround
		r.hear("Batumi Ground, Colt 1-1, request taxi")
		r.run(8)
		r.hear(x)
		if r.last == "" || !strings.Contains(r.last, want) {
			t.Errorf("%q -> %q", x, r.last)
		}
	}
}

// The pressure is given in the aircraft's unit, then in the other one.
func TestPressure(t *testing.T) {
	for typ, want := range map[string]string{
		"F-16C_50": "altimeter 29.92, QNH 1013, ", "FA-18C_hornet": "altimeter 29.92, QNH 1013, ", "A-10C_2": "altimeter 29.92, QNH 1013, ",
		"M-2000C": "QNH 1013, altimeter 29.92, ", "MiG-21Bis": "QNH 1013, 760 millimeters, ", "": "QNH 1013, altimeter 29.92, ",
	} {
		r := newRig(t, "parking")
		r.e.QNH, r.e.Tr.Own.Type = 1013.2, typ
		if g := r.e.qnhText(); g != want {
			t.Errorf("%s : %q", typ, g)
		}
		toFrench(r.e.qnhText(), "", func(s string) { t.Error("no translation:", s) })
	}
	for _, x := range []string{
		"taxi holding point Delta runway 31, altimeter two niner niner seven, Colt 1-1",
		"taxi holding point Delta runway 31, two nine nine seven, Colt 1-1",
		"holding point Delta runway 31, QNH one zero one five, Colt 1-1",
		"altimeter 29.97, QNH 1015, holding point Delta 31, contact tower 131.0, Colt 1-1",
	} {
		r := newRig(t, "parking")
		r.e.Tr.Own.Type = "F-16C_50"
		r.p.Svc = svcGround
		r.hear("Batumi Ground, Colt 1-1, request taxi")
		r.want("altimeter 29.97, QNH 1015")
		if g := readbackText(r.p.last); strings.Contains(g, "QNH") || !strings.Contains(g, "altimeter 29.97") {
			t.Error(g)
		}
		r.run(8)
		r.hear(x)
		if r.last != "" {
			t.Errorf("%q -> %q", x, r.last)
		}
	}
	if g := spoken("altimeter 29.92, QNH 1013"); !strings.Contains(g, "altimeter two niner niner two") || !strings.Contains(g, "Q N H one zero one") {
		t.Error(g)
	}
}

// The tower has the aircraft line up, then clears it; it clears straight away only on request.
func TestLineUpFirst(t *testing.T) {
	r := newRig(t, "hold")
	r.hear("Batumi Tower, Colt 1-1, ready for departure")
	r.want("line up and wait")
	r.hear("Line up and wait runway " + r.p.Rwy + ", Colt 1-1")
	r.want("")
	if r.last != "" {
		t.Error("reply to the readback:", r.last)
	}
	r.until(120, "clearance once lined up", r.said("cleared for takeoff"))
	if o := r.e.Tr.Own; !o.onRunway(batumi) || r.e.turning(r.p, o) {
		t.Error("cleared before being lined up")
	}
	r.hear("Rollway " + r.p.Rwy + ", clear for Tikov, colt one one.") // flight of 27/12
	if r.last != "" {
		t.Error("readback:", r.last)
	}
	r.until(120, "en l'air", func() bool { return r.p.Phase == phDep })
	for _, s := range []string{"request immediate departure", "ready for expedited takeoff", "ready for departure, request expedite takeoff"} {
		r := newRig(t, "hold")
		r.hear("Batumi Tower, Colt 1-1, " + s)
		r.want("cleared for takeoff")
	}
	// Already lined up, with a climb requested in the same message.
	r = newRig(t, "hold")
	r.hear("Batumi Tower, Colt 1-1, ready for departure")
	r.run(25)
	if r.p.Phase == phLineup {
		r.hear("Colt 1-1, lined up on runway, ready for departure, request unrestricted climb to eight thousand feet")
		r.want("unrestricted climb approved")
	}
}

// The transponder code is given at taxi, then kept.
func TestGroundSquawk(t *testing.T) {
	r := newRig(t, "parking")
	r.e.Tr.Own.Type = "F-16C_50"
	r.p.Svc = svcGround
	r.hear("Batumi Ground, Colt 1-1, request taxi")
	r.want("squawk " + r.p.Code)
	if r.p.Code == "" {
		t.Fatal("no code")
	}
	r.run(8)
	wrong := "1234"
	if r.p.Code == wrong {
		wrong = "4321"
	}
	r.hear("Colt 1-1, taxi to holding point Delta runway 31, squawk " + wrong)
	r.want("negative, squawk " + r.p.Code)
	r.run(8)
	r.hear("Colt 1-1, squawk " + r.p.Code)
	if r.last != "" {
		t.Error(r.last)
	}
	r = newRig(t, "parking")
	r.e.Tr.Own.Type = "MiG-15bis"
	r.hear("Batumi Ground, Colt 1-1, request taxi")
	if strings.Contains(r.last, "squawk") {
		t.Error("no transponder on board:", r.last)
	}
}
