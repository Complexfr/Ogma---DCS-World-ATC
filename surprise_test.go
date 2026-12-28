package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func surRig(t *testing.T, place string) *rig {
	r := newRig(t, place)
	r.e.Surprise, r.e.Often = true, surpriseEvery(20)
	return r
}

func talksText(l []*Talk) (s string) {
	for _, k := range l {
		for _, x := range k.Lines {
			s += k.Svc + " | " + x.Text + "\n"
		}
	}
	return
}

// Coupés par défaut, et rien ne se passe avant l'heure.
func TestSurpriseOff(t *testing.T) {
	if defaults().Surprise {
		t.Fatal("cochés par défaut")
	}
	r := newRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.run(3600)
	if r.e.Air.sur.kind != "" || r.e.shut(r.e.F) != nil {
		t.Error("imprévu alors que l'option est coupée")
	}
}

func TestSurpriseTiming(t *testing.T) {
	r := surRig(t, "parking")
	r.run(2)
	d := r.e.Air.sur.next.Sub(r.now)
	if d < 9*time.Minute || d > 31*time.Minute {
		t.Error("échéance :", d)
	}
	r.run(40 * 60)
	if r.e.Air.sur.kind != "" {
		t.Error("imprévu au parking, sans contact")
	}
}

func TestSurpriseKinds(t *testing.T) {
	for _, k := range []string{"detresse", "piste", "ferme"} {
		for _, fr := range []bool{false, true} {
			r := surRig(t, "inbound")
			r.hear("Batumi Tower, Colt 1-1, inbound for landing")
			r.run(10)
			r.e.French = fr
			r.e.surpriseStart(r.p, k)
			said := talksText(r.e.chatter(true, nil))
			t.Log(k, said)
			if (k == "detresse") != strings.Contains(strings.ToLower(said), "mayday mayday mayday") {
				t.Error(k, "appel de détresse :", said)
			}
			n := len(r.out)
			r.run(40)
			all := strings.Join(r.out[n:], "\n")
			if w := map[bool]string{false: "closed", true: "fermée"}[fr]; !strings.Contains(all, w) {
				t.Errorf("%s : %q", k, all)
			}
			if r.e.shutView() == "" || !strings.HasSuffix(r.e.shutView(), "Imprévu d'Ogma.") {
				t.Error("fenêtre :", r.e.shutView())
			}
			if k == "ferme" {
				if !fr {
					r.hear("Colt 1-1, request divert")
					r.want("diversion approved")
				}
				continue
			}
			for i := 0; i < 600 && r.e.Air.sur.kind != ""; i++ {
				r.run(1)
				r.s.Own.pos = r.e.F.Center().Add(Vec{12 * nm, 8 * nm})
			}
			r.run(10)
			if r.e.shut(r.e.F) != nil || !slices.ContainsFunc(r.out, func(s string) bool { return strings.Contains(s, "resume approach") || strings.Contains(s, "reprenez") }) {
				t.Error(k, "piste non rendue :", r.out[n:])
			}
			if r.e.Air.sur.next.Sub(r.now) < 5*time.Minute {
				t.Error("deux imprévus d'affilée")
			}
		}
	}
}

// Un vrai problème du pilote, ou un vrai avion qui se pose, passe avant.
func TestSurpriseYields(t *testing.T) {
	for _, say := range []string{"mayday mayday mayday, engine failure", "minimum fuel", "pan pan pan"} {
		r := surRig(t, "inbound")
		r.hear("Batumi Tower, Colt 1-1, inbound for landing")
		r.run(10)
		r.e.surpriseStart(r.p, "piste")
		r.run(10)
		r.hear("Batumi Tower, Colt 1-1, " + say)
		if r.e.shut(r.e.F) != nil || r.e.Air.sur.kind != "" {
			t.Error("piste encore fermée après", say)
		}
		r.run(5)
		if r.e.surprisable() != nil {
			t.Error("nouvel imprévu pendant une urgence")
		}
	}
	r := surRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.run(5)
	r.e.surpriseStart(r.p, "piste")
	r.run(5)
	r.s.npc("F-16C_50", r.s.F.From(r.s.F.ArrCalm, 2.5*nm, 0), 800, 150, r.s.npcLand(2.5*nm)...)
	r.run(8)
	if r.e.shut(r.e.F) != nil {
		t.Error("un avion se pose sur une piste fermée")
	}
}

// Personne n'est surpris en courte finale, à l'alignement ou au décollage.
func TestSurpriseWhen(t *testing.T) {
	r := surRig(t, "inbound")
	r.hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.run(12)
	if r.e.surprisable() == nil {
		t.Fatal("arrivée non retenue")
	}
	r.p.Phase = phCleared
	r.s.Own.pos, r.s.Own.hdg = batumi.From(r.p.Rwy, 2*nm, 0), batumi.RwyHdg(r.p.Rwy)
	r.run(2)
	if r.e.surprisable() != nil {
		t.Error("en courte finale")
	}
}

func TestSurpriseFrench(t *testing.T) {
	bad := map[string]bool{}
	for _, w := range []string{"mayday mayday mayday, Uzi 1-1, engine failure, 12 miles north, request immediate landing", "hydraulic failure, electrical failure, fire warning light", "roger mayday, runway 13, cleared to land, emergency services standing by",
		"runway 13 closed, emergency traffic on the runway, expect 5 minutes", "runway 13 closed, debris on the runway, expect 5 minutes", "runway 13 closed, vehicle on the runway, expect 5 minutes", "runway 13 closed, disabled aircraft on the runway, expect 5 minutes", "runway vacated, thank you", "roger, emergency services will meet you"} {
		toFrench("Uzi 1-1, "+w, "Uzi 1-1", func(x string) { bad[x] = true })
	}
	if len(bad) > 0 {
		t.Error(bad)
	}
}

// « Hold » répond à « say intentions, hold or divert ».
func TestClosedWait(t *testing.T) {
	for _, s := range []string{"we will hold", "holding", "hold", "I'll wait", "roger, holding", fromFrench("j'attends"), fromFrench("on patiente")} {
		r := surRig(t, "inbound")
		r.hear("Batumi Tower, Colt 1-1, inbound for landing")
		r.run(10)
		r.e.surpriseStart(r.p, "piste")
		r.run(10)
		r.hear("Colt 1-1, " + s)
		r.want("hold clear of runway")
	}
}
