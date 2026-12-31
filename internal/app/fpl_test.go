package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/party"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

func TestPlanRead(t *testing.T) {
	p, err := model.Plan{Call: " Colt 1-1 ", Map: "Caucase", Dep: "Batumi", Dest: "Kutaisi", Off: "9h05", Level: 900000, Rules: "ifr", N: 0, Notes: "<b>été</b>"}.Normal()
	if err != nil || p.Off != "09:05" || p.Level != 60000 || p.Rules != "IFR" || p.N != 1 || p.Call != "Colt 1-1" || strings.Contains(p.Notes, "<") {
		t.Fatalf("%+v %v", p, err)
	}
	l, err := party.ReadPlans("salut !\n" + p.Code() + "\net le mien " + model.Plan{Call: "Uzi 2", Map: "Syrie", Dest: "Incirlik"}.Code() + " merci")
	if err != nil || len(l) != 2 || l[0] != p || l[1].Call != "Uzi 2" {
		t.Errorf("codes: %+v %v", l, err)
	}
	b, _ := json.Marshal(struct {
		Ogma string `json:"ogma"`
		model.Plan
	}{party.PlanTag, p})
	_ = b
	q := p
	q.Ogma = party.PlanTag
	b, _ = json.Marshal(q)
	if l, err := party.ReadPlans("\ufeff" + string(b)); err != nil || l[0] != p {
		t.Errorf("file: %+v %v", l, err)
	}
	for _, x := range []string{"", "{}", `{"ogma":"x"}`, model.PlanCode, model.PlanCode + "abc", p.Code()[:60], `{"ogma":"` + party.PlanTag + `","call":"a"}`, `{"ogma":"` + party.PlanTag + `","call":"a","map":"Lune","dep":"b"}`, strings.Repeat("a", 1<<19)} {
		if l, err := party.ReadPlans(x); err == nil {
			t.Errorf("accepted: %.40q %+v", x, l)
		}
	}
}

func TestPlanFlight(t *testing.T) {
	r := newCrewRig(t, "parking")
	a := r.a
	file := func(s string) {
		t.Helper()
		if _, err := a.Plans.PlanCmd(s); err != nil {
			t.Fatal(err)
		}
	}
	r.want(r.say("Batumi Ground, Colt 1-1, confirm flight plan"), "no flight plan on file")
	file(`{"do":"file","plan":{"call":"Colt 1-1","map":"Caucase","dep":"Batumi","dest":"Kutaisi","off":"14:30","level":18000,"route":"DCT","n":2,"rules":"IFR"}}`)
	r.want(r.say("Batumi Ground, Colt 1-1, request start-up"), "flight plan received")
	if x := r.say("Colt 1-1, request taxi"); strings.Contains(x, "received") {
		t.Errorf("acknowledged twice: %s", x)
	}
	if a.Own().Flight != 2 {
		t.Error("number of aircraft ignored")
	}
	x := r.say("Colt 1-1, confirm flight plan on file")
	r.want(x, "flight plan on file to Kutaisi, flight level 180, estimated off-block time 1430")
	r.want(r.say("Colt 1-1, request IFR clearance"), "cleared to Kutaisi via flight planned route")
	r.want(r.say("Colt 1-1, close flight plan"), "flight plan closed at")
	if a.Plans.Book.Mine.Closed == "" {
		t.Error("not closed")
	}
	// Read back on the next launch.
	b := newApp(a.Dir)
	if b.Plans.Book.Mine == nil || b.Plans.Book.Mine.Closed == "" || b.E.Plans.Plan.Dest == nil || b.E.Plans.Plan.Dest.Name != "Kutaisi" {
		t.Errorf("after restart: %+v", b.Plans.Book.Mine)
	}
	// A plan for another map does not interfere.
	file(`{"do":"file","plan":{"call":"Colt 1-1","map":"Syrie","dest":"Incirlik"}}`)
	r.want(r.say("Colt 1-1, confirm flight plan"), "no flight plan on file")

	// Take-off, then arrival at the destination.
	file(`{"do":"file","plan":{"call":"Colt 1-1","map":"Caucase","dep":"Kutaisi","dest":"Batumi"}}`)
	p, f := a.Own(), a.Plans.Book.Mine
	a.E.Plans.PlanTick(p, &traffic.Track{AltFt: 3000, GS: 250, Pos: geo.Vec{X: 9000, Y: 9000}}, true)
	if f.Active == "" {
		t.Error("not activated in flight")
	}
	p.Phase = model.PhRollout
	stop := &traffic.Track{Ground: true, GS: 10, Pos: a.E.F.Parking}
	r.n = len(a.Log)
	a.E.Plans.PlanTick(p, stop, false)
	a.E.Plans.PlanTick(p, stop, true)
	a.E.Plans.PlanTick(p, stop, true)
	if s := r.heard(); strings.Count(s, "flight plan closed at") != 1 || f.Closed == "" {
		t.Errorf("closing: %q", s)
	}
}

func TestPlanBook(t *testing.T) {
	a := newApp(t.TempDir())
	m := srs.Mate{Guid: "g", Pilot: "Bob"}
	p1, _ := model.Plan{Call: "Viper 1", Pilot: "Bob", Map: "Caucase", Dest: "Batumi"}.Normal()
	p2 := p1
	p2.Level = 9000
	cast := func(l ...model.Plan) string {
		var s []string
		for _, p := range l {
			s = append(s, strings.TrimPrefix(p.Code(), model.PlanCode))
		}
		return strings.Join(s, ",")
	}
	m.Plans = cast(p1)
	a.Plans.PlanHear(m)
	m.Plans = cast(p2) + ",zut," + strings.Repeat("a", party.PlanSize+1)
	a.Plans.PlanHear(m)
	if len(a.Plans.Book.Got) != 1 || a.Plans.Book.Got[0].Plan.Level != 9000 || a.Plans.Book.Got[0].From != "Bob" {
		t.Fatalf("corrected plan: %+v", a.Plans.Book.Got)
	}
	if f := a.Plans.Book.PlanOf("Caucase", []string{"[ESC] Bob"}); f == nil {
		t.Error("player not recognised by name")
	}
	if f := a.Plans.Book.PlanOf("Caucase", []string{"Zoe", "viper 1"}); f == nil {
		t.Error("player not recognised by callsign")
	}
	if a.Plans.Book.PlanOf("Syrie", []string{"Bob"}) != nil || a.Plans.Book.PlanOf("Caucase", []string{"Zoe"}) != nil {
		t.Error("plan given to the wrong player")
	}
	if a.Plans.PlanCast() != "" {
		t.Error("a plan received through SRS is sent back")
	}
	if _, err := a.Plans.PlanCmd(`{"do":"import","text":"` + (model.Plan{Call: "Uzi 3", Map: "Caucase", Dep: "Batumi"}).Code() + `"}`); err != nil {
		t.Fatal(err)
	}
	if a.Plans.PlanCast() == "" {
		t.Error("a plan received as a file must be passed on")
	}
	m.Plans = ""
	a.Plans.PlanHear(m)
	if len(a.Plans.Book.Got) != 1 || a.Plans.Book.Got[0].Plan.Call != "Uzi 3" {
		t.Errorf("withdrawal: %+v", a.Plans.Book.Got)
	}
	a.Plans.Book.Got[0].At = time.Now().Add(-20 * time.Hour)
	a.Plans.SavePlans()
	if b := newApp(a.Dir); len(b.Plans.Book.Got) != 0 {
		t.Error("old plan kept")
	}
	// The friends' form contains nothing personal and remains valid HTML.
	a.Cfg.Callsign, a.Cfg.Pilot = "Secret 9", "MonPseudo"
	a.Plans.PlanCmd(`{"do":"file","plan":{"call":"Secret 9","pilot":"MonPseudo","map":"Caucase","dep":"Batumi","notes":"privé"}}`)
	h := string(a.Plans.PlanPage(false))
	if strings.Contains(h, "Secret 9") || strings.Contains(h, "MonPseudo") || strings.Contains(h, "privé") || strings.Contains(h, "/*DONNEES*/") || !strings.Contains(h, `"Kutaisi"`) {
		t.Error("form")
	}
	if !strings.Contains(string(a.Plans.PlanPage(true)), "Secret 9") {
		t.Error("Ogma page not prefilled")
	}
}
