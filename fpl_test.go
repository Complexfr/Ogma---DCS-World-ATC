package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPlanRead(t *testing.T) {
	p, err := Plan{Call: " Colt 1-1 ", Map: "Caucase", Dep: "Batumi", Dest: "Kutaisi", Off: "9h05", Level: 900000, Rules: "ifr", N: 0, Notes: "<b>été</b>"}.normal()
	if err != nil || p.Off != "09:05" || p.Level != 60000 || p.Rules != "IFR" || p.N != 1 || p.Call != "Colt 1-1" || strings.Contains(p.Notes, "<") {
		t.Fatalf("%+v %v", p, err)
	}
	l, err := readPlans("salut !\n" + p.code() + "\net le mien " + Plan{Call: "Uzi 2", Map: "Syrie", Dest: "Incirlik"}.code() + " merci")
	if err != nil || len(l) != 2 || l[0] != p || l[1].Call != "Uzi 2" {
		t.Errorf("codes : %+v %v", l, err)
	}
	b, _ := json.Marshal(struct {
		Ogma string `json:"ogma"`
		Plan
	}{planTag, p})
	_ = b
	q := p
	q.Ogma = planTag
	b, _ = json.Marshal(q)
	if l, err := readPlans("\ufeff" + string(b)); err != nil || l[0] != p {
		t.Errorf("fichier : %+v %v", l, err)
	}
	for _, x := range []string{"", "{}", `{"ogma":"x"}`, planCode, planCode + "abc", p.code()[:60], `{"ogma":"` + planTag + `","call":"a"}`, `{"ogma":"` + planTag + `","call":"a","map":"Lune","dep":"b"}`, strings.Repeat("a", 1<<19)} {
		if l, err := readPlans(x); err == nil {
			t.Errorf("accepté : %.40q %+v", x, l)
		}
	}
}

func TestPlanFlight(t *testing.T) {
	r := newCrewRig(t, "parking")
	a := r.a
	file := func(s string) {
		t.Helper()
		if _, err := a.planCmd(s); err != nil {
			t.Fatal(err)
		}
	}
	r.want(r.say("Batumi Ground, Colt 1-1, confirm flight plan"), "no flight plan on file")
	file(`{"do":"file","plan":{"call":"Colt 1-1","map":"Caucase","dep":"Batumi","dest":"Kutaisi","off":"14:30","level":18000,"route":"DCT","n":2,"rules":"IFR"}}`)
	r.want(r.say("Batumi Ground, Colt 1-1, request start-up"), "flight plan received")
	if x := r.say("Colt 1-1, request taxi"); strings.Contains(x, "received") {
		t.Errorf("accusé deux fois : %s", x)
	}
	if a.own().Flight != 2 {
		t.Error("nombre d'avions ignoré")
	}
	x := r.say("Colt 1-1, confirm flight plan on file")
	r.want(x, "flight plan on file to Kutaisi, flight level 180, estimated off-block time 1430")
	r.want(r.say("Colt 1-1, request IFR clearance"), "cleared to Kutaisi via flight planned route")
	r.want(r.say("Colt 1-1, close flight plan"), "flight plan closed at")
	if a.plans.Mine.Closed == "" {
		t.Error("pas clôturé")
	}
	// Relu au lancement suivant.
	b := newApp(a.dir)
	if b.plans.Mine == nil || b.plans.Mine.Closed == "" || b.e.Plan.Dest == nil || b.e.Plan.Dest.Name != "Kutaisi" {
		t.Errorf("après relance : %+v", b.plans.Mine)
	}
	// Un plan pour une autre carte ne gêne pas.
	file(`{"do":"file","plan":{"call":"Colt 1-1","map":"Syrie","dest":"Incirlik"}}`)
	r.want(r.say("Colt 1-1, confirm flight plan"), "no flight plan on file")

	// Décollage, puis arrivée à destination.
	file(`{"do":"file","plan":{"call":"Colt 1-1","map":"Caucase","dep":"Kutaisi","dest":"Batumi"}}`)
	p, f := a.own(), a.plans.Mine
	a.e.planTick(p, &Track{AltFt: 3000, GS: 250, Pos: Vec{9000, 9000}}, true)
	if f.Active == "" {
		t.Error("pas activé en vol")
	}
	p.Phase = phRollout
	stop := &Track{Ground: true, GS: 10, Pos: a.e.F.Parking}
	r.n = len(a.log)
	a.e.planTick(p, stop, false)
	a.e.planTick(p, stop, true)
	a.e.planTick(p, stop, true)
	if s := r.heard(); strings.Count(s, "flight plan closed at") != 1 || f.Closed == "" {
		t.Errorf("clôture : %q", s)
	}
}

func TestPlanBook(t *testing.T) {
	a := newApp(t.TempDir())
	m := mate{guid: "g", pilot: "Bob"}
	p1, _ := Plan{Call: "Viper 1", Pilot: "Bob", Map: "Caucase", Dest: "Batumi"}.normal()
	p2 := p1
	p2.Level = 9000
	cast := func(l ...Plan) string {
		var s []string
		for _, p := range l {
			s = append(s, strings.TrimPrefix(p.code(), planCode))
		}
		return strings.Join(s, ",")
	}
	m.plans = cast(p1)
	a.planHear(m)
	m.plans = cast(p2) + ",zut," + strings.Repeat("a", planSize+1)
	a.planHear(m)
	if len(a.plans.Got) != 1 || a.plans.Got[0].Plan.Level != 9000 || a.plans.Got[0].From != "Bob" {
		t.Fatalf("plan corrigé : %+v", a.plans.Got)
	}
	if f := a.plans.planOf("Caucase", []string{"[ESC] Bob"}); f == nil {
		t.Error("joueur non reconnu par son pseudo")
	}
	if f := a.plans.planOf("Caucase", []string{"Zoe", "viper 1"}); f == nil {
		t.Error("joueur non reconnu par son indicatif")
	}
	if a.plans.planOf("Syrie", []string{"Bob"}) != nil || a.plans.planOf("Caucase", []string{"Zoe"}) != nil {
		t.Error("plan donné au mauvais joueur")
	}
	if a.planCast() != "" {
		t.Error("un plan reçu par SRS est renvoyé")
	}
	if _, err := a.planCmd(`{"do":"import","text":"` + (Plan{Call: "Uzi 3", Map: "Caucase", Dep: "Batumi"}).code() + `"}`); err != nil {
		t.Fatal(err)
	}
	if a.planCast() == "" {
		t.Error("un plan reçu en fichier doit suivre")
	}
	m.plans = ""
	a.planHear(m)
	if len(a.plans.Got) != 1 || a.plans.Got[0].Plan.Call != "Uzi 3" {
		t.Errorf("retrait : %+v", a.plans.Got)
	}
	a.plans.Got[0].At = time.Now().Add(-20 * time.Hour)
	a.savePlans()
	if b := newApp(a.dir); len(b.plans.Got) != 0 {
		t.Error("vieux plan gardé")
	}
	// Le formulaire des copains ne contient rien de personnel et reste du HTML valide.
	a.cfg.Callsign, a.cfg.Pilot = "Secret 9", "MonPseudo"
	a.planCmd(`{"do":"file","plan":{"call":"Secret 9","pilot":"MonPseudo","map":"Caucase","dep":"Batumi","notes":"privé"}}`)
	h := string(a.planPage(false))
	if strings.Contains(h, "Secret 9") || strings.Contains(h, "MonPseudo") || strings.Contains(h, "privé") || strings.Contains(h, "/*DONNEES*/") || !strings.Contains(h, `"Kutaisi"`) {
		t.Error("formulaire")
	}
	if !strings.Contains(string(a.planPage(true)), "Secret 9") {
		t.Error("page d'Ogma non préremplie")
	}
}
