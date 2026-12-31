package atc_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

func TestIFRDeparture(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.Tuned("ground", "Batumi Ground, Colt 1-1, request IFR clearance to Kutaisi, flight level 160")
	r.Want("cleared to Kutaisi")
	r.Want("expect flight level 160")
	r.Run(8)
	r.Tuned("ground", "Colt 1-1, roger")
	r.Want("read back squawk")
	r.Run(4)
	r.Tuned("ground", "cleared to Kutaisi, runway 31, 5000 feet, squawk "+r.P.Code+", Colt 1-1")
	r.Want("readback correct")
	r.Run(6)
	r.Tuned("ground", "Colt 1-1 request start-up")
	r.Run(6)
	r.Tuned("ground", "Colt 1-1 request taxi")
	r.Want("taxi to")
	r.Run(120)
	r.Tuned("tower", "Batumi Tower, Colt 1-1, ready for departure")
	r.Cleared()
	r.Want("when airborne contact Batumi Approach")
	r.Until(120, "décollage", func() bool { return !r.E.Tr.Own.Ground && r.E.Tr.Own.AltFt > 900 })
	r.Tuned("approach", "Batumi Approach, Colt 1-1, passing 1000 feet")
	r.Want("identified, climb flight level 160, own navigation direct Kutaisi")
	r.Run(10)
	r.Tuned("approach", "Colt 1-1 request flight level 200")
	r.Want("climb flight level 200")
}

func TestILSApproach(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Tuned("approach", "Batumi Approach, Colt 1-1, request ILS approach")
	r.Want("vectors for I L S approach runway 13, frequency 110.3")
	ok := r.Said("cleared I L S approach runway 13")
	r.Until(600, "clairance ILS", ok)
	r.Until(300, "axe", func() bool { return r.E.OnAxis(r.P, r.E.Tr.Own, 0.3) })
	r.Tuned("approach", "Colt 1-1 established on the localizer")
	r.Want("contact Batumi Tower")
	r.Run(8)
	r.Tuned("tower", "Batumi Tower, Colt 1-1, established ILS runway 13")
	r.Want("continue approach runway 13")
	n := len(r.Out)
	r.Until(400, "atterrissage", r.Stopped2)
	for _, s := range r.Out[n:] {
		if strings.Contains(s, "go around") || strings.Contains(s, "Approach") {
			t.Error("unexpected:", s)
		}
	}
}

func TestTalkdown(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Tuned("approach", "Batumi Approach, Colt 1-1, request radar approach")
	r.Want("vectors for precision radar approach")
	r.Until(900, "guidage", func() bool { return r.P.IFR.Talk })
	n := len(r.Out)
	r.Until(500, "atterrissage", r.Stopped2)
	all := strings.Join(r.Out[n:], "\n")
	for _, w := range []string{"approaching glide path", "begin descent now", "on course", "on glide path", "from touchdown", "cleared to land", "at decision height", "approaching threshold", "contact Batumi Ground"} {
		if !strings.Contains(all, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Contains(all, "go around") {
		t.Error("unexpected go-around")
	}
}

func TestMissedAndCancel(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Tuned("approach", "Batumi Approach, Colt 1-1, request ILS approach")
	r.Until(900, "axe", func() bool { return r.P.IFR.Fix && r.E.OnAxis(r.P, r.E.Tr.Own, 0.3) })
	r.Tuned("approach", "Colt 1-1 established")
	r.Run(8)
	r.Tuned("tower", "Batumi Tower, Colt 1-1, on final")
	r.Run(60)
	r.Tuned("tower", "Colt 1-1 going around")
	r.Want("contact Batumi Approach")
	r.Run(5)
	r.Tuned("approach", "Batumi Approach, Colt 1-1 with you")
	r.Want("vectors for I L S approach")
	r.Run(5)
	r.Tuned("approach", "Colt 1-1 request holding")
	r.Want("inbound track")
	r.Run(5)
	r.Tuned("approach", "Colt 1-1 cancel IFR")
	r.Want("I F R cancelled")
}

// The pilot replies during the guidance: nothing must send them elsewhere.
func TestTalkdownReplies(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.Tuned("approach", "Batumi Approach, Colt 1-1, request radar approach")
	r.Until(900, "autorisation", func() bool { return r.P.Phase == model.PhCleared })
	for _, s := range []string{"cleared to land runway 13, Colt 1-1", "roger", "banana spoon", "on final"} {
		r.Last = ""
		r.Tuned("approach", s)
		if r.Last != "" {
			t.Errorf("%q -> %q", s, r.Last)
		}
	}
}

// Airfields without safe guidance, and maps without a known ILS.
func TestIFROtherFields(t *testing.T) {
	for _, c := range []struct{ m, f, say, want string }{
		{"Caucase", "Tbilisi", "request ILS approach", "unable vectors due to terrain"},
		{"Caucase", "Mozdok", "request ILS approach", "I L S not available"},
		{"Caucase", "Gudauta", "request radar approach", "unable vectors runway"},
		{"Caucase", "Batumi", "request instrument approach", "precision radar"},
	} {
		f := geo.FieldNamed(c.m, c.f)
		e := atc.New(f)
		s := sim.New(f)
		s.Place("far")
		last := ""
		e.Out = func(_ *model.Pilot, x string) { last = x }
		now := time.Unix(1e9, 0)
		e.Now = func() time.Time { return now }
		p := e.Pilot("own", "Colt 1-1")
		for i := 0; i < 12; i++ {
			now = now.Add(250 * time.Millisecond)
			s.Step(0.25, p)
			s.Feed(e, now)
		}
		e.Hear(p, "Colt 1-1 "+c.say)
		t.Log(c.f, last)
		if !strings.Contains(last, c.want) {
			t.Errorf("%s : %q", c.f, last)
		}
	}
}

// The flight plan follows the pilot up to the approach at the arrival airfield.
func TestIFRDestination(t *testing.T) {
	r := simkit.NewRig(t, "far")
	k := geo.FieldNamed("Caucase", "Kobuleti")
	r.Tuned("approach", "Batumi Approach, Colt 1-1, request IFR clearance to Kobuleti, 5000 feet")
	r.Want("direct Kobuleti")
	r.E.Receive(r.P, "Kobuleti Approach, Colt 1-1, with you", []float64{k.Freqs(station.Approach)[0]})
	if r.E.F != k || !strings.Contains(r.Last, "approach") {
		t.Errorf("%s : %q", r.E.F.Name, r.Last)
	}
	fmt.Println(r.Last)
}
