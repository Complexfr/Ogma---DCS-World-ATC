package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func (r *rig) tuned(svc, s string) {
	r.t.Helper()
	if m := r.e.Receive(r.p, s, []float64{r.e.F.Freqs(svc)[0]}); m != "" {
		r.t.Errorf("%q on %s: %s", s, svc, m)
	}
	r.p = r.e.Pilot("own", "Colt 1-1")
}

func TestIFRDeparture(t *testing.T) {
	r := newRig(t, "parking")
	r.tuned("ground", "Batumi Ground, Colt 1-1, request IFR clearance to Kutaisi, flight level 160")
	r.want("cleared to Kutaisi")
	r.want("expect flight level 160")
	r.run(8)
	r.tuned("ground", "Colt 1-1, roger")
	r.want("read back squawk")
	r.run(4)
	r.tuned("ground", "cleared to Kutaisi, runway 31, 5000 feet, squawk "+r.p.Code+", Colt 1-1")
	r.want("readback correct")
	r.run(6)
	r.tuned("ground", "Colt 1-1 request start-up")
	r.run(6)
	r.tuned("ground", "Colt 1-1 request taxi")
	r.want("taxi to")
	r.run(120)
	r.tuned("tower", "Batumi Tower, Colt 1-1, ready for departure")
	r.cleared()
	r.want("when airborne contact Batumi Approach")
	r.until(120, "décollage", func() bool { return !r.e.Tr.Own.Ground && r.e.Tr.Own.AltFt > 900 })
	r.tuned("approach", "Batumi Approach, Colt 1-1, passing 1000 feet")
	r.want("identified, climb flight level 160, own navigation direct Kutaisi")
	r.run(10)
	r.tuned("approach", "Colt 1-1 request flight level 200")
	r.want("climb flight level 200")
}

func TestILSApproach(t *testing.T) {
	r := newRig(t, "far")
	r.tuned("approach", "Batumi Approach, Colt 1-1, request ILS approach")
	r.want("vectors for I L S approach runway 13, frequency 110.3")
	ok := r.said("cleared I L S approach runway 13")
	r.until(600, "clairance ILS", ok)
	r.until(300, "axe", func() bool { return r.e.onAxis(r.p, r.e.Tr.Own, 0.3) })
	r.tuned("approach", "Colt 1-1 established on the localizer")
	r.want("contact Batumi Tower")
	r.run(8)
	r.tuned("tower", "Batumi Tower, Colt 1-1, established ILS runway 13")
	r.want("continue approach runway 13")
	n := len(r.out)
	r.until(400, "atterrissage", r.stopped2)
	for _, s := range r.out[n:] {
		if strings.Contains(s, "go around") || strings.Contains(s, "Approach") {
			t.Error("unexpected:", s)
		}
	}
}

func (r *rig) stopped2() bool { return r.e.Tr.Own.Ground && r.p.Phase == phRollout }

func TestTalkdown(t *testing.T) {
	r := newRig(t, "far")
	r.tuned("approach", "Batumi Approach, Colt 1-1, request radar approach")
	r.want("vectors for precision radar approach")
	r.until(900, "guidage", func() bool { return r.p.IFR.Talk })
	n := len(r.out)
	r.until(500, "atterrissage", r.stopped2)
	all := strings.Join(r.out[n:], "\n")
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
	r := newRig(t, "far")
	r.tuned("approach", "Batumi Approach, Colt 1-1, request ILS approach")
	r.until(900, "axe", func() bool { return r.p.IFR.Fix && r.e.onAxis(r.p, r.e.Tr.Own, 0.3) })
	r.tuned("approach", "Colt 1-1 established")
	r.run(8)
	r.tuned("tower", "Batumi Tower, Colt 1-1, on final")
	r.run(60)
	r.tuned("tower", "Colt 1-1 going around")
	r.want("contact Batumi Approach")
	r.run(5)
	r.tuned("approach", "Batumi Approach, Colt 1-1 with you")
	r.want("vectors for I L S approach")
	r.run(5)
	r.tuned("approach", "Colt 1-1 request holding")
	r.want("inbound track")
	r.run(5)
	r.tuned("approach", "Colt 1-1 cancel IFR")
	r.want("I F R cancelled")
}

func TestProcedureIntents(t *testing.T) {
	for _, c := range []struct{ s, want string }{
		{"request IFR clearance to Senaki", "ifr"}, {"request clearance to Kobuleti", "ifr"}, {"request I L S approach runway 13", "ifr"}, {"request PAR approach", "ifr"},
		{"request GCA", "ifr"}, {"request descent to 5000 feet", "level"}, {"request flight level 200", "level"}, {"request angels 15", "level"}, {"request holding", "holding"},
		{"localizer established", "final"}, {"established ILS", "final"}, {"going missed", "goaround"}, {"cancel IFR", "cancelifr"}, {"request orbit left", "orbit"},
		{"request flight following", "follow"}, {"request simulated flameout", "sfo"}, {"high key", "highkey"}, {"low key", "lowkey"}, {"request cross runway 13", "crossrwy"},
		{"holding short runway 13", "ready"}, {"request landing", "landing"}, {"cleared to land runway 13", "landing"}, {"going around", "goaround"}, {"request vectors", "vectors"},
	} {
		if q := parse("Colt 1-1 "+c.s, "Colt 1-1", nil, batumi); q.Intent != c.want {
			t.Errorf("%q -> %s %.2f [%s], want %s", c.s, q.Intent, q.Score, q.Norm, c.want)
		}
	}
	for s, v := range map[string]int{"flight level 1 6 0": 16000, "flight level 240": 24000, "angels 15": 15000, "5 thousand feet": 5000, "5000 feet": 5000, "1 2 thousand 5 hundred": 12500} {
		if g := levelOf(s); g != v {
			t.Errorf("%q -> %d", s, g)
		}
	}
}

// The pilot replies during the guidance: nothing must send them elsewhere.
func TestTalkdownReplies(t *testing.T) {
	r := newRig(t, "far")
	r.tuned("approach", "Batumi Approach, Colt 1-1, request radar approach")
	r.until(900, "autorisation", func() bool { return r.p.Phase == phCleared })
	for _, s := range []string{"cleared to land runway 13, Colt 1-1", "roger", "banana spoon", "on final"} {
		r.last = ""
		r.tuned("approach", s)
		if r.last != "" {
			t.Errorf("%q -> %q", s, r.last)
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
		f := fieldNamed(c.m, c.f)
		e := newEngine(f)
		s := newSim(f)
		s.Place("far")
		last := ""
		e.Out = func(_ *Pilot, x string) { last = x }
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
	r := newRig(t, "far")
	k := fieldNamed("Caucase", "Kobuleti")
	r.tuned("approach", "Batumi Approach, Colt 1-1, request IFR clearance to Kobuleti, 5000 feet")
	r.want("direct Kobuleti")
	r.e.Receive(r.p, "Kobuleti Approach, Colt 1-1, with you", []float64{k.Freqs(svcApproach)[0]})
	if r.e.F != k || !strings.Contains(r.last, "approach") {
		t.Errorf("%s : %q", r.e.F.Name, r.last)
	}
	fmt.Println(r.last)
}
