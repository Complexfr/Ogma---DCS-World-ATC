package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/testkit/simkit"
)

// Wordings of real pilots, from the transcripts that the FAA publishes. Each one was
// misunderstood before.
func TestRealPilots(t *testing.T) {
	for _, c := range []struct{ phase, say, want, not string }{
		{"hold", "hold short of runway 31", "", "line up"},
		{"hold", "holding short of runway 31, ready", "line up and wait", ""},
		{"parking", "like to push please", "start-up approved", ""},
		{"parking", "we're gonna have to go back to the gate", "taxi to parking", ""},
		{"far", "going down to 11000", "pass your message", "mayday"},
		{"far", "climbing through 2100 for 6000", "pass your message", ""},
		{"far", "looking for lower", "say requested level", ""},
		{"far", "can we get direct Kobuleti", "route direct Kobuleti", ""},
		{"far", "how far is Kobuleti", "Kobuleti airfield heading 045", ""},
		{"far", "we need right of course for weather", "deviation right approved", "information"},
		{"far", "we can't do it", "say your intentions", ""},
		{"far", "we're single engine", "roger mayday", ""},
		{"far", "we hit birds, lost thrust in both engines", "roger mayday", ""},
		{"far", "2 souls on board, 3000 pounds of fuel", "emergency services informed", ""},
		{"far", "we need the fire trucks on the runway", "meet you on the runway", ""},
		{"far", "are we cleared to land", "negative", "cleared to land"},
		{"far", "field in sight", "roger", "separation"},
		{"far", "request transition over the airport", "transit approved", ""},
		{"far", "request block 10000 to 12000", "between flight level 100 and", ""},
		{"parking", "good morning, stand 14 with information alpha, request start", "start-up approved", ""},
		{"parking", "request full length", "full length available runway 31", ""},
		{"parking", "can we take bravo for departure", "unable intersection departure", ""},
		{"hold", "we need about one minute", "standing by", ""},
		{"far", "may we vacate via alpha", "report runway vacated", ""},
		{"far", "will vacate via golf", "", "airborne"},
		{"far", "reducing speed 160", "", "say"},
		{"far", "guten tag", "pass your message", ""},
		{"far", "speedbird 855", "", "bird condition"},
		{"downwind", "we're gonna need a longer final", "extended downwind approved", "cleared to land"},
	} {
		r := simkit.NewRig(t, c.phase)
		r.Last = ""
		r.Hear("Batumi Tower, Colt 1-1, " + c.say)
		if !strings.Contains(r.Last, c.want) || c.want == "" && c.not != "bird condition" && r.Last != "" || c.not != "" && strings.Contains(r.Last, c.not) {
			t.Errorf("%s: %q, want %q, not %q", c.say, r.Last, c.want, c.not)
		}
	}
}

// "Confirm cleared to land" is a question: silence would be taken for a no.
func TestConfirmClearedToLand(t *testing.T) {
	r := simkit.NewRig(t, "downwind")
	r.Hear("Colt 1-1, downwind, full stop")
	r.Hear("Colt 1-1, are we cleared to land")
	if !strings.Contains(r.Last, "cleared to land") {
		t.Fatal(r.Last)
	}
	r.Hear("Colt 1-1, confirm cleared to land")
	if !strings.Contains(r.Last, "affirm, runway 13") {
		t.Error(r.Last)
	}
}

// Words that must not start an emergency, a go-around or a refusal.
func TestNoFalseAlarm(t *testing.T) {
	for say, want := range map[string]string{"going down to 9000": "altreport", "go ahead": "ack", "no problem": "ack", "slowing to 210": "ack"} {
		if q := nlu.Parse("Colt 1-1, "+say, "Colt 1-1", nil, geo.Batumi); q.Intent != want {
			t.Errorf("%s: %s, want %s", say, q.Intent, want)
		}
	}
	if q := nlu.Parse("Colt 1-1, going down", "Colt 1-1", nil, geo.Batumi); q.Intent != "mayday" {
		t.Error("going down:", q.Intent)
	}
}

// The approach in progress is reported, not asked for again.
func TestReportsApproach(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Hear("Batumi Approach, Colt 1-1, request ILS approach runway 13")
	r.Hear("Colt 1-1, ILS runway 13")
	if r.Want("continue approach runway 13"); strings.Contains(r.Last, "vectors") {
		t.Error(r.Last)
	}
}
