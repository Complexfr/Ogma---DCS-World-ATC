package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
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
	p.Airing(first)
	due("at the start of the message", true)
	r.Hear("left heading two seven zero, Colt 1-1")
	p.LastAt = r.Now.Add(time.Second) // the end of the message: see Voices.spoken
	due("read back before its end", false)
	r.E.SetField(geo.FieldNamed("Caucase", "Kutaisi"))
	due("after a change of airfield on the way", false)

	r.E.Say(p, "vector", "", "turn right heading 090")
	r.Now = r.Now.Add(time.Second)
	p.Replied = true
	p.Airing(first)
	due("when an older message starts", false)
	p.Airing(p.Msgs)
	due("when its turn comes", true)
}
