package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

func TestFrequencies(t *testing.T) {
	r := fly(t, geo.Batumi, "", "parking")
	say := func(f float64, s string) string {
		r.Last = ""
		r.Now = r.Now.Add(8 * time.Second)
		return r.E.Receive(r.P, s, []float64{f})
	}
	if why := say(131.0, "Batumi Ground, Colt 1-1, request taxi"); r.Last != "" || !strings.Contains(why, "Batumi Ground est sur 131.2") {
		t.Errorf("ground called on the tower frequency: %q %q", r.Last, why)
	}
	if why := say(124.3, "Batumi Tower, Colt 1-1, radio check"); r.Last != "" || why == "" {
		t.Error("heard on an empty frequency:", r.Last, why)
	}
	say(131.0, "Colt 1-1, request taxi")
	r.Want("contact Batumi Ground on 131.2")
	say(131.2, "Batumi Ground, Colt 1-1, request taxi")
	r.Want("Batumi Ground, taxi to holding point Delta")
	r.Want("contact Batumi Tower on 131.0 when ready")
	say(131.2, "tower on 131.0, Colt 1-1")
	if r.Last != "" {
		t.Error("needless answer:", r.Last)
	}
	r.Until(300, "stop", func() bool { return r.Stopped() && len(r.S.Own.Q) == 0 })
	say(131.2, "Colt 1-1 ready for departure")
	r.Want("contact Batumi Tower")
	say(260.0, "Batumi Tower, Colt 1-1, ready for departure") // same tower, on UHF
	r.Want("Batumi Tower, runway 31")
	r.Cleared()

	r = fly(t, geo.Batumi, "", "far")
	say(131.4, "Batumi Approach, Colt 1-1, request vectors for visual approach")
	r.Want("radar contact")
	r.Until(600, "handoff to tower", r.Said("contact Batumi Tower on 131.0"))
	r.Until(300, "rappel", r.Said("contact Batumi Tower on 131.0"))
	for _, s := range r.Out {
		if strings.Contains(s, "cleared to land") {
			t.Error("approach gave a landing clearance")
		}
	}
	r.Until(300, "finale", func() bool { d, _ := geo.Batumi.Rel("13", r.E.Tr.Own.Pos); return d < 6*geo.Nm })
	say(131.0, "Batumi Tower, Colt 1-1, final runway 13")
	r.Want("cleared to land")
	r.Until(400, "sol", r.Said("contact Batumi Ground on 131.2"))

	// Another airfield is contacted on its own frequency.
	r = fly(t, geo.Batumi, "", "inbound")
	say(133.0, "Colt 1-1, inbound for landing")
	r.Want("Kobuleti Tower")
}

func TestCallsigns(t *testing.T) {
	r := fly(t, geo.Batumi, "", "parking")
	r.P.Names = []string{phrase.RadioName("[ESC] Rémi_01"), "Nouveau Surnom", "Colt 1-1"}
	if r.P.Names[0] != "Remi 01" {
		t.Error(r.P.Names)
	}
	for _, c := range []struct{ say, want string }{
		{"Batumi Tower, Colt one one, radio check", "Colt 1-1, "}, {"Batumi Tower, Nouveau Surnom, radio check", "Nouveau Surnom, "},
		{"Batumi Tower, nuvo sur nom, radio check", "Nouveau Surnom, "}, {"Tower, Remi zero one, radio check", "Remi 01, "}, {"radio check", "Remi 01, "},
		{"Colt 1-1, request taxi", "Colt 1-1, "}, {"runway 31, Nouveau Surnom", ""}} {
		r.Hear(c.say)
		if !strings.HasPrefix(r.Last, c.want) || c.want == "" && r.Last != "" {
			t.Errorf("%q -> %q, want %q (%+v)", c.say, r.Last, c.want, nlu.Parse(c.say, r.P.Accepted(), nil, geo.Batumi).Norm)
		}
	}
}
