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

// The end of an older message does not ask again for a readback already given.
func TestSpokenLate(t *testing.T) {
	r := toldRig(t, "inbound", station.Approach, model.PhInbound, "", "", "")
	r.E.Say(r.P, "vector", "", "turn left heading 270")
	first := r.P.Msgs
	r.E.SetField(geo.FieldNamed("Caucase", "Kutaisi"))
	r.E.Say(r.P, "vector", "", "turn right heading 090")
	r.P.TalkAt = r.Now.Add(time.Second)
	later := r.Now.Add(2 * time.Second)
	if r.P.Spoken(first, later); r.P.Due(later) {
		t.Error("the former message makes the last one due again")
	}
	if r.P.Spoken(r.P.Msgs, later); !r.P.LastAt.Equal(later) {
		t.Error("the delay of the last message does not start at its end")
	}
}
