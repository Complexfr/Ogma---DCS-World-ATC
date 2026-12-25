package main

import (
	"strings"
	"testing"
	"time"
)

func TestFrequencies(t *testing.T) {
	r := fly(t, batumi, "", "parking")
	say := func(f float64, s string) string {
		r.last = ""
		r.now = r.now.Add(8 * time.Second)
		return r.e.Receive(r.p, s, []float64{f})
	}
	if why := say(131.0, "Batumi Ground, Colt 1-1, request taxi"); r.last != "" || !strings.Contains(why, "Batumi Ground est sur 131.2") {
		t.Errorf("sol appelé sur la tour : %q %q", r.last, why)
	}
	if why := say(124.3, "Batumi Tower, Colt 1-1, radio check"); r.last != "" || why == "" {
		t.Error("entendu sur une fréquence vide :", r.last, why)
	}
	say(131.0, "Colt 1-1, request taxi")
	r.want("contact Batumi Ground on 131.2")
	say(131.2, "Batumi Ground, Colt 1-1, request taxi")
	r.want("Batumi Ground, taxi to holding point Delta")
	r.want("contact Batumi Tower on 131.0 when ready")
	say(131.2, "tower on 131.0, Colt 1-1")
	if r.last != "" {
		t.Error("réponse inutile :", r.last)
	}
	r.until(300, "arrêt", func() bool { return r.stopped() && len(r.s.Own.q) == 0 })
	say(131.2, "Colt 1-1 ready for departure")
	r.want("contact Batumi Tower")
	say(260.0, "Batumi Tower, Colt 1-1, ready for departure") // même tour, en UHF
	r.want("Batumi Tower, runway 31")
	r.want("cleared for takeoff")

	r = fly(t, batumi, "", "far")
	say(131.4, "Batumi Approach, Colt 1-1, request vectors for visual approach")
	r.want("radar contact")
	r.until(600, "passage à la tour", r.said("contact Batumi Tower on 131.0"))
	r.until(300, "rappel", r.said("contact Batumi Tower on 131.0"))
	for _, s := range r.out {
		if strings.Contains(s, "cleared to land") {
			t.Error("l'approche a donné une clairance d'atterrissage")
		}
	}
	r.until(300, "finale", func() bool { d, _ := batumi.Rel("13", r.e.Tr.Own.Pos); return d < 6*nm })
	say(131.0, "Batumi Tower, Colt 1-1, final runway 13")
	r.want("cleared to land")
	r.until(400, "sol", r.said("contact Batumi Ground on 131.2"))

	// Un autre terrain se contacte par sa fréquence.
	r = fly(t, batumi, "", "inbound")
	say(133.0, "Colt 1-1, inbound for landing")
	r.want("Kobuleti Tower")
}

func TestCallsigns(t *testing.T) {
	r := fly(t, batumi, "", "parking")
	r.p.Names = []string{radioName("[ESC] Rémi_01"), "Nouveau Surnom", "Colt 1-1"}
	if r.p.Names[0] != "Remi 01" {
		t.Error(r.p.Names)
	}
	for _, c := range []struct{ say, want string }{
		{"Batumi Tower, Colt one one, radio check", "Colt 1-1, "}, {"Batumi Tower, Nouveau Surnom, radio check", "Nouveau Surnom, "},
		{"Batumi Tower, nuvo sur nom, radio check", "Nouveau Surnom, "}, {"Tower, Remi zero one, radio check", "Remi 01, "}, {"radio check", "Remi 01, "},
		{"Colt 1-1, request taxi", "Colt 1-1, "}, {"runway 31, Nouveau Surnom", ""}} {
		r.hear(c.say)
		if !strings.HasPrefix(r.last, c.want) || c.want == "" && r.last != "" {
			t.Errorf("%q -> %q, attendu %q (%+v)", c.say, r.last, c.want, parse(c.say, r.p.accepted(), nil, batumi).Norm)
		}
	}
}

func TestServiceFrequencies(t *testing.T) {
	for _, f := range fields {
		for _, svc := range []string{svcGround, svcTower, svcApproach} {
			for _, x := range f.Freqs(svc) {
				if x == 121.5 || x == 243 {
					t.Error(f.Name, svc, "sur une fréquence de détresse")
				}
			}
		}
	}
	if batumi.FreqText(svcTower) != "131.0" || batumi.FreqText(svcGround) != "131.2" || batumi.FreqText(svcApproach) != "131.4" {
		t.Error("fréquences de Batumi")
	}
}
