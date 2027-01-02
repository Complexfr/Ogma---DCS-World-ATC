package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// A wrong readback belongs to the controller who heard it: the first call to another one is a new message.
func TestCorrectionEndsWithContact(t *testing.T) {
	kutaisi := geo.FieldNamed("Caucase", "Kutaisi")
	for call, want := range map[string]string{
		"Kutaisi Tower, Colt 1-1, maintaining 5000 feet": "roger",
		"Kutaisi Tower, Colt 1-1, approaching 5000":      "confirm to land",
		"Kutaisi Tower, Colt 1-1, maintaining 7000 feet": "roger", // not compared with the former instruction
	} {
		r := toldRig(t, "far", station.Civil, model.PhEnroute, "", "", "descend 5000 feet")
		r.Hear("descend six thousand feet, Colt 1-1")
		r.Want("negative, descend 5000 feet")
		r.Now, r.Last = r.Now.Add(6*time.Second), ""
		if why := r.E.Receive(r.P, call, kutaisi.Freqs(station.Tower)[:1]); why != "" {
			t.Fatal(why)
		}
		if !strings.Contains(r.Last, want) || r.P.Wrong != nil {
			t.Errorf("%s: %q, want %q; correction %+v", call, r.Last, want, r.P.Wrong)
		}
	}
}

// The same with the same service of another region, without a handoff.
func TestCorrectionEndsWithRegion(t *testing.T) {
	r := toldRig(t, "far", station.Civil, model.PhEnroute, "", "", "")
	here := geo.ZoneOf[geo.Batumi]
	r.P.Zone = here
	call := func(z *geo.Zone, say string) string {
		r.Now, r.Last = r.Now.Add(6*time.Second), ""
		if why := r.E.Receive(r.P, say, z.Freqs(station.Civil)[:1]); why != "" {
			t.Fatal(why)
		}
		return r.Last
	}
	r.E.Say(r.P, "", "", "descend 5000 feet")
	if s := call(here, "descend six thousand feet, Colt 1-1"); !strings.Contains(s, "negative, descend 5000 feet") {
		t.Fatalf("not corrected: %q", s)
	}
	for _, z := range geo.ZonesOn("Caucase") {
		if z != here && len(z.Freqs(station.Civil)) > 0 {
			if s := call(z, z.Station(station.Civil)+", Colt 1-1, maintaining 7000 feet"); strings.Contains(s, "negative") {
				t.Errorf("%s corrects the instruction of another region: %q", z.Name, s)
			}
			return
		}
	}
	t.Fatal("a single region")
}

// The position called by its name is the one that answers, even while the radios of the cockpit are unknown.
func TestCorrectionWithoutRadios(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.Hear("Batumi Ground, Colt 1-1, request taxi")
	r.Want("QNH 1015")
	r.Now, r.Last = r.Now.Add(6*time.Second), ""
	if why := r.E.Receive(r.P, "QNH one zero one three, Colt 1-1", geo.Batumi.Freqs(station.Ground)[:1]); why != "" {
		t.Fatal(why)
	}
	r.Want("negative, QNH 1015")
}

// Without the radios of the cockpit, the name of the position called is enough to tell them apart.
func TestCorrectionByName(t *testing.T) {
	for _, c := range []struct {
		told, call string
		on         []float64
		fixed      bool
	}{
		{station.Approach, "Batumi Approach", nil, true},
		{station.Approach, "Batumi Tower", nil, false},
		{station.Civil, "Tbilisi Radar", geo.ZoneOf[geo.Batumi].Freqs(station.Civil)[:1], true},
		{station.Civil, "Rostov Control", geo.ZoneOf[geo.FieldNamed("Caucase", "Anapa")].Freqs(station.Civil)[:1], false},
	} {
		r := simkit.NewRig(t, "final")
		r.P.Hail, r.P.Contacted = c.told, true
		r.E.Say(r.P, "", "", "descend 5000 feet")
		r.Now, r.Last = r.Now.Add(6*time.Second), ""
		if text := c.call + ", Colt 1-1, maintaining 7000 feet"; c.on == nil {
			r.Hear(text)
		} else if why := r.E.Receive(r.P, text, c.on); why != "" {
			t.Fatal(why)
		}
		if strings.Contains(r.Last, "negative, descend 5000") != c.fixed {
			t.Errorf("told by %s, %s answers %q", c.told, c.call, r.Last)
		}
	}
}

// A correction still waits for the right value when the radios of the cockpit become known: the pilot has not
// changed position.
func TestCorrectionUntilRadios(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.Hear("Batumi Ground, Colt 1-1, request taxi")
	r.Now = r.Now.Add(6 * time.Second)
	r.Hear("QNH one zero one three, Colt 1-1")
	r.Want("negative, QNH 1015")
	r.Now, r.Last = r.Now.Add(6*time.Second), ""
	if why := r.E.Receive(r.P, "taxi to holding point runway 31, QNH 1015, Colt 1-1", geo.Batumi.Freqs(station.Ground)[:1]); why != "" {
		t.Fatal(why)
	}
	if r.Last != "" || r.P.Wrong != nil {
		t.Errorf("answer %q, correction %v", r.Last, r.P.Wrong)
	}
}

// A sector drawn by the player may have the name of a country, and stays itself when it is drawn again.
func TestSenderOfSector(t *testing.T) {
	e := atc.New(geo.Batumi)
	p := e.Pilot("own", "Colt 1-1")
	p.Svc, p.Zone = station.Civil, &geo.Zone{Name: "Georgia", Map: "Caucase"}
	p.Telling(e.Sender(p, p.Svc))
	if !e.SaidHere(p) {
		t.Error("not the same position")
	}
	p.Zone = &geo.Zone{Name: "Georgia", Map: "Caucase", Drawn: true}
	if e.SaidHere(p) {
		t.Error("the sector is taken for the country")
	}
	p.Telling(e.Sender(p, p.Svc))
	p.Zone = &geo.Zone{Name: "Georgia", Map: "Caucase", Drawn: true}
	if !e.SaidHere(p) {
		t.Error("the sector drawn again is taken for another one")
	}
}

// An instruction is read back once. The pilot may answer before its end, or while it waits behind another
// message: what they said then was for that one.
func TestReadBackOnce(t *testing.T) {
	r := toldRig(t, "far", station.Civil, model.PhEnroute, "", "", "")
	p := r.P
	due := func(when string, want bool) {
		t.Helper()
		if got := p.Due(r.Now); got != want {
			t.Errorf("%s: a readback is due: %v", when, got)
		}
	}
	r.E.Say(p, "vector", "", "turn left heading 270")
	first := p.Msgs
	p.Airing(first, r.Now)
	due("at the start of the message", true)
	r.Hear("left heading two seven zero, Colt 1-1")
	p.LastAt = r.Now.Add(time.Second) // the end of the message: see Voices.spoken
	due("read back before its end", false)
	r.E.SetField(geo.FieldNamed("Caucase", "Kutaisi"))
	due("after a change of airfield on the way", false)

	r.E.Say(p, "vector", "", "turn right heading 090")
	r.Now = r.Now.Add(time.Second)
	p.Replied = true
	p.Airing(first, r.Now)
	due("when an older message starts", false)
	p.Airing(p.Msgs, r.Now)
	due("when its turn comes", true)
}
