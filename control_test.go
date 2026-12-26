package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestControlScreen(t *testing.T) {
	r := newCrewRig(t, "parking")
	a := r.a
	do := func(f string, x ...any) {
		t.Helper()
		if err := a.command([]byte(fmt.Sprintf(`{"cmd":"controle","arg":%q}`, fmt.Sprintf(f, x...)))); err != nil {
			t.Errorf("%s : %v", fmt.Sprintf(f, x...), err)
		}
	}
	atc := func(n int) (l []string) {
		for _, x := range a.log[n:] {
			if x.Who == "atc" {
				l = append(l, x.Text)
			}
		}
		return
	}
	do(`{"do":"hold","svc":"ground","on":true}`)
	n := len(a.log)
	a.hear("Batumi Ground, Colt 1-1, request taxi", "")
	if l := atc(n); len(l) != 0 {
		t.Errorf("Ogma parle sur une position tenue : %q", l)
	}
	if len(a.control.asks) != 1 {
		t.Fatalf("%d propositions", len(a.control.asks))
	}
	k := a.control.asks[0]
	if k.svc != svcGround || !strings.Contains(k.text, "taxi") {
		t.Errorf("proposition : %+v", k)
	}
	b, err := json.Marshal(a.controlView())
	if err != nil || !strings.Contains(string(b), "request taxi") || !strings.Contains(string(b), `"held":true`) {
		t.Errorf("vue : %v %s", err, b)
	}
	do(`{"do":"say","id":%d}`, k.id)
	if l := atc(n); len(l) != 1 || l[0] != k.text {
		t.Errorf("dit : %q", l)
	}
	if err := a.command([]byte(fmt.Sprintf(`{"cmd":"controle","arg":"{\"do\":\"say\",\"id\":%d}"}`, k.id))); err == nil {
		t.Error("proposition dite deux fois")
	}
	// Une autre position reste à Ogma.
	n = len(a.log)
	a.hear("Batumi Tower, Colt 1-1, radio check", "")
	if l := atc(n); len(l) != 1 {
		t.Errorf("la tour devait répondre : %q", l)
	}
	// Ordre et texte libre, sur la position tenue seulement.
	if err := a.controlCmd(`{"do":"free","key":"own","svc":"tower","order":"land"}`); err == nil {
		t.Error("ordre accepté sans tenir la position")
	}
	do(`{"do":"hold","svc":"tower","on":true}`)
	n = len(a.log)
	do(`{"do":"free","key":"own","svc":"tower","order":"land"}`)
	p := a.own()
	if l := atc(n); len(l) != 1 || !strings.Contains(l[0], "cleared to land") || p.Phase != phCleared {
		t.Errorf("atterrissage : %q, %s", l, p.Phase)
	}
	n = len(a.log)
	do(`{"do":"free","key":"own","svc":"tower","text":"nice weather today"}`)
	if l := atc(n); len(l) != 1 || l[0] != "Colt 1-1, nice weather today" {
		t.Errorf("libre : %q", l)
	}
	// Délai : Ogma finit par parler.
	do(`{"do":"delay","delay":10}`)
	a.control.asks = nil
	a.hear("Batumi Tower, Colt 1-1, radio check", "")
	n = len(a.log)
	a.controlTick(time.Now().Add(5 * time.Second))
	if len(atc(n)) != 0 {
		t.Error("trop tôt")
	}
	a.controlTick(time.Now().Add(15 * time.Second))
	if len(atc(n)) != 1 || len(a.control.asks) != 0 {
		t.Error("le délai ne marche pas")
	}
	// La voix du contrôleur n'est pas un pilote et efface sa proposition.
	a.hear("Batumi Tower, Colt 1-1, radio check", "")
	ask := a.control.asks[0].text
	if !a.controlSaid(ask, a.e.F.Freqs(svcTower)) || len(a.control.asks) != 0 {
		t.Error("voix du contrôleur non reconnue")
	}
	if a.controlSaid(ask, a.e.F.Freqs(svcApproach)) {
		t.Error("position non tenue prise pour la sienne")
	}
	do(`{"do":"hold","svc":"tower","on":false}`)
	n = len(a.log)
	a.hear("Batumi Tower, Colt 1-1, radio check", "")
	if len(atc(n)) != 1 {
		t.Error("Ogma ne reprend pas la position")
	}
	for _, x := range []string{`x`, `{"do":"zut"}`, `{"do":"hold","svc":"zut","on":true}`, `{"do":"free","key":"zut","svc":"ground","text":"a"}`, `{"do":"free","key":"own","svc":"ground"}`} {
		if a.controlCmd(x) == nil {
			t.Errorf("accepté : %s", x)
		}
	}
}

func TestControlFrench(t *testing.T) {
	r := newCrewRig(t, "parking")
	r.a.e.French = true
	for _, o := range orders {
		s := o.text
		if strings.Contains(s, "%s") {
			s = fmt.Sprintf(s, "13")
		}
		heardMsg(r.a.own(), r.a.e.french(svcTower, "Colt 1-1, "+s+".", "Colt 1-1"))
		if g := r.a.e.french(svcTower, "Colt 1-1, "+s+".", "Colt 1-1"); strings.Contains(g, "runway") || strings.Contains(g, "position") && strings.Contains(g, "hold") || strings.Contains(g, "clear") {
			t.Errorf("%s : %s", o.key, g)
		} else {
			t.Log(g)
		}
	}
}

// Toutes les cartes, y compris celles sans contrôle en route.
func TestControlFields(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range fields {
		if seen[f.Map] {
			continue
		}
		seen[f.Map] = true
		a := newApp(t.TempDir())
		a.e.SetField(f)
		for _, s := range heldSvcs {
			a.controlCmd(`{"do":"hold","svc":"` + s + `","on":true}`)
		}
		if v := a.controlView(); len(v["positions"].([]map[string]any)) < 3 {
			t.Errorf("%s : %v", f.Map, v["positions"])
		}
	}
}

// Une personne qui prend une position prend aussi la main sur le serveur.
func TestElectionWant(t *testing.T) {
	now := time.Now()
	a, b := election{}, election{}
	la := func() []mate { return []mate{{guid: "b", role: b.role}} }
	lb := func() []mate { return []mate{{guid: "a", role: a.role}} }
	run := func(sec int) {
		for range sec {
			now = now.Add(time.Second)
			a.step("a", true, true, la(), false, now)
			b.step("b", true, true, lb(), false, now)
		}
	}
	run(10)
	if a.role != roleATC || b.role == roleATC {
		t.Fatalf("départ : %s %s", a.role, b.role)
	}
	b.want = true
	run(10)
	if b.role != roleATC || a.role != roleReady {
		t.Errorf("la personne n'a pas la main : %s %s", a.role, b.role)
	}
	run(60)
	if b.role != roleATC {
		t.Error("main perdue")
	}
	a.want = true // deux contrôleurs : le premier garde la main
	run(30)
	if b.role != roleATC || a.role == roleATC {
		t.Errorf("deux contrôleurs : %s %s", a.role, b.role)
	}
}
