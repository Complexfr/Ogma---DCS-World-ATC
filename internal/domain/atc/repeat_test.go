package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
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
		r := simkit.NewRig(t, "parking")
		r.P.Svc = station.Ground
		r.Hear("Batumi Ground, Colt 1-1, request taxi")
		if !strings.Contains(r.Last, "taxi to") {
			t.Fatal(r.Last)
		}
		if !strings.Contains(r.Last, "runway 27") { // the runway depends on the simulated wind
			x = strings.NewReplacer("27", r.P.Rwy, "two seven", strings.Join(strings.Split(r.P.Rwy, ""), " "), "zero nine", strings.Join(strings.Split(r.P.Rwy, ""), " ")).Replace(x)
		}
		x = strings.NewReplacer("November", "Delta", "one two three decimal", "one three one decimal").Replace(x) // what ATC says here
		r.Run(8)
		r.Hear(x)
		if r.Last != "" {
			t.Errorf("%q\n  -> %q", x, r.Last)
		}
	}
	// What always deserves a reply.
	for x, want := range map[string]string{
		"Taxi to holding point runway 09, will contact tower when ready, Colt 1-1": "negative",
		"Say again, Colt 1-1":              "taxi to",
		"Colt 1-1, ready for departure":    "",
		"Batumi Ground, request QNH, Colt": "QNH",
	} {
		r := simkit.NewRig(t, "parking")
		r.P.Svc = station.Ground
		r.Hear("Batumi Ground, Colt 1-1, request taxi")
		r.Run(8)
		r.Hear(x)
		if r.Last == "" || !strings.Contains(r.Last, want) {
			t.Errorf("%q -> %q", x, r.Last)
		}
	}
}

// The pressure is given in the aircraft's unit, then in the other one.
func TestPressure(t *testing.T) {
	for typ, want := range map[string]string{
		"F-16C_50": "altimeter 29.92, QNH 1013, ", "FA-18C_hornet": "altimeter 29.92, QNH 1013, ", "A-10C_2": "altimeter 29.92, QNH 1013, ",
		"M-2000C": "QNH 1013, altimeter 29.92, ", "MiG-21Bis": "QNH 1013, 760 millimeters, ", "L-39C": "QNH 1013, 760 millimeters, ", "JF-17": "altimeter 29.92, QNH 1013, ", "": "QNH 1013, altimeter 29.92, ",
	} {
		r := simkit.NewRig(t, "parking")
		r.E.QNH, r.E.Tr.Own.Type = 1013.2, typ
		if g := r.E.QnhText(); g != want {
			t.Errorf("%s : %q", typ, g)
		}
		french.ToFrench(r.E.QnhText(), "", func(s string) { t.Error("no translation:", s) })
	}
	for _, x := range []string{
		"taxi holding point Delta runway 31, altimeter two niner niner seven, Colt 1-1",
		"taxi holding point Delta runway 31, two nine nine seven, Colt 1-1",
		"holding point Delta runway 31, QNH one zero one five, Colt 1-1",
		"altimeter 29.97, QNH 1015, holding point Delta 31, contact tower 131.0, Colt 1-1",
	} {
		r := simkit.NewRig(t, "parking")
		r.E.Tr.Own.Type = "F-16C_50"
		r.P.Svc = station.Ground
		r.Hear("Batumi Ground, Colt 1-1, request taxi")
		r.Want("altimeter 29.97, QNH 1015")
		if g := model.ReadbackText(r.P.Last); strings.Contains(g, "QNH") || !strings.Contains(g, "altimeter 29.97") {
			t.Error(g)
		}
		r.Run(8)
		r.Hear(x)
		if r.Last != "" {
			t.Errorf("%q -> %q", x, r.Last)
		}
	}
	if g := phrase.Spoken("altimeter 29.92, QNH 1013"); !strings.Contains(g, "altimeter two niner niner two") || !strings.Contains(g, "Q N H one zero one") {
		t.Error(g)
	}
}

// The tower has the aircraft line up, then clears it; it clears straight away only on request.
func TestLineUpFirst(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	r.Hear("Batumi Tower, Colt 1-1, ready for departure")
	r.Want("line up and wait")
	r.Hear("Line up and wait runway " + r.P.Rwy + ", Colt 1-1")
	r.Want("")
	if r.Last != "" {
		t.Error("reply to the readback:", r.Last)
	}
	r.Until(120, "clearance once lined up", r.Said("cleared for takeoff"))
	if o := r.E.Tr.Own; !o.OnRunway(geo.Batumi) || r.E.Turning(r.P, o) {
		t.Error("cleared before being lined up")
	}
	r.Hear("Rollway " + r.P.Rwy + ", clear for Tikov, colt one one.") // flight of 27/12
	if r.Last != "" {
		t.Error("readback:", r.Last)
	}
	r.Until(120, "en l'air", func() bool { return r.P.Phase == model.PhDep })
	for _, s := range []string{"request immediate departure", "ready for expedited takeoff", "ready for departure, request expedite takeoff"} {
		r := simkit.NewRig(t, "hold")
		r.Hear("Batumi Tower, Colt 1-1, " + s)
		r.Want("cleared for takeoff")
	}
	// Already lined up, with a climb requested in the same message.
	r = simkit.NewRig(t, "hold")
	r.Hear("Batumi Tower, Colt 1-1, ready for departure")
	r.Run(25)
	if r.P.Phase == model.PhLineup {
		r.Hear("Colt 1-1, lined up on runway, ready for departure, request unrestricted climb to eight thousand feet")
		r.Want("unrestricted climb approved")
	}
}

// The transponder code is given at taxi, then kept.
func TestGroundSquawk(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.E.Tr.Own.Type = "F-16C_50"
	r.P.Svc = station.Ground
	r.Hear("Batumi Ground, Colt 1-1, request taxi")
	r.Want("squawk " + r.P.Code)
	if r.P.Code == "" {
		t.Fatal("no code")
	}
	r.Run(8)
	wrong := "1234"
	if r.P.Code == wrong {
		wrong = "4321"
	}
	r.Hear("Colt 1-1, taxi to holding point Delta runway 31, squawk " + wrong)
	r.Want("negative, squawk " + r.P.Code)
	r.Run(8)
	r.Hear("Colt 1-1, squawk " + r.P.Code)
	if r.Last != "" {
		t.Error(r.Last)
	}
	r = simkit.NewRig(t, "parking")
	r.E.Tr.Own.Type = "MiG-15bis"
	r.Hear("Batumi Ground, Colt 1-1, request taxi")
	if strings.Contains(r.Last, "squawk") {
		t.Error("no transponder on board:", r.Last)
	}
}
