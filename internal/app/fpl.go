package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	rand "math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"ogma/assets"
	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/store"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Filed flight plans: filled in within Ogma, received as a file or a code, or sent
// by another Ogma through the SRS server.

const (
	planTag  = "Ogma, plan de vol"
	maxPlans = 60
	planSize = 6000 // maximum plan code length
	planLife = 18 * time.Hour
)

type planBook struct {
	Mine *model.Filed   `json:"mine"`
	Got  []*model.Filed `json:"got"`
}

var rePlanCode = regexp.MustCompile(model.PlanCode + `([A-Za-z0-9_-]+)`)

// readPlans finds the plans in a file or pasted text.
func readPlans(text string) (l []model.Plan, err error) {
	if len(text) > 1<<18 {
		return nil, errors.New("ce fichier est trop gros")
	}
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	add := func(b []byte) {
		var p model.Plan
		if json.Unmarshal(b, &p) != nil {
			err = errors.New("ce plan de vol est illisible")
			return
		}
		n, e := p.Normal()
		if e != nil {
			err = e
			return
		}
		if len(l) < maxPlans {
			l = append(l, n)
		}
	}
	if strings.HasPrefix(text, "{") {
		var t struct{ Ogma string }
		if json.Unmarshal([]byte(text), &t) != nil || t.Ogma != planTag {
			return nil, errors.New("ce n'est pas un plan de vol Ogma")
		}
		add([]byte(text))
	} else {
		for _, m := range rePlanCode.FindAllStringSubmatch(text, maxPlans) {
			if b, e := base64.RawURLEncoding.DecodeString(m[1]); e == nil {
				add(b)
			} else {
				err = errors.New("ce code est incomplet : copie-le en entier")
			}
		}
	}
	if len(l) > 0 {
		return l, nil
	}
	if err == nil {
		err = errors.New("aucun plan de vol dans ce texte")
	}
	return nil, err
}

func newPlanID() string { return fmt.Sprintf("%08x", rand.Uint32()) }

func (a *App) loadPlans() {
	b, err := os.ReadFile(filepath.Join(a.dir, "plans.json"))
	if err != nil || json.Unmarshal(b, &a.plans) != nil {
		a.plans = planBook{}
		return
	}
	ok := func(f *model.Filed) bool {
		if f == nil || time.Since(f.At) > planLife {
			return false
		}
		n, err := f.Plan.Normal()
		f.Plan = n
		return err == nil
	}
	if !ok(a.plans.Mine) {
		a.plans.Mine = nil
	}
	a.plans.Got = slices.DeleteFunc(a.plans.Got, func(f *model.Filed) bool { return !ok(f) })
}

func (a *App) savePlans() {
	b, _ := json.Marshal(a.plans)
	store.ReplaceFile(filepath.Join(a.dir, "plans.json"), b)
}

// flightPlan converts a filed plan for the engine.
func (a *App) enginePlan(f *model.Filed) model.FlightPlan {
	return model.FlightPlan{Dest: geo.FieldNamed(f.Plan.Map, f.Plan.Dest), Level: f.Plan.Level, File: f, Save: a.savePlans}
}

// planOf finds the plan received from a player, by name or callsign.
func (b *planBook) planOf(m string, names []string) *model.Filed {
	for _, by := range []func(model.Plan) string{func(p model.Plan) string { return p.Pilot }, func(p model.Plan) string { return p.Call }} {
		for _, f := range b.Got {
			k := phrase.RadioName(by(f.Plan))
			if f.Plan.Map == m && len(k) > 2 && slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(phrase.RadioName(n), k) }) {
				return f
			}
		}
	}
	return nil
}

// receive stores a plan from elsewhere. True if it is new.
func (a *App) receivePlan(p model.Plan, src, from, guid string) bool {
	b := &a.plans
	for _, f := range b.Got {
		if f.Plan == p {
			if src == "srs" && f.Src == "srs" {
				f.Guid = guid
			}
			return false
		}
	}
	n := &model.Filed{ID: newPlanID(), Src: src, From: from, Guid: guid, At: time.Now(), Plan: p}
	for i, f := range b.Got { // same flight, corrected plan
		if strings.EqualFold(f.Plan.Call, p.Call) && strings.EqualFold(f.Plan.Pilot, p.Pilot) && f.Plan.Map == p.Map && (src != "srs" || f.Src != "srs" || f.Guid == guid || f.Guid == "") {
			b.Got[i] = n
			return true
		}
	}
	if len(b.Got) >= maxPlans {
		b.Got = b.Got[1:]
	}
	b.Got = append(b.Got, n)
	return true
}

// planCast gives the other Ogmas the local plan and those received as files.
func (a *App) planCast() string {
	var l []string
	n := 0
	add := func(f *model.Filed) {
		if c := strings.TrimPrefix(f.Plan.Code(), model.PlanCode); len(c) < planSize && n+len(c) < 40000 {
			l, n = append(l, c), n+len(c)
		}
	}
	if f := a.plans.Mine; f != nil && f.Closed == "" {
		add(f)
	}
	for _, f := range a.plans.Got {
		if f.Src == "fichier" && f.Closed == "" {
			add(f)
		}
	}
	return strings.Join(l, ",")
}

// planHear reads the plans announced by another Ogma, and removes those it
// withdrew (lock held).
func (a *App) planHear(m srs.Mate) {
	if a.planSeen == nil {
		a.planSeen = map[string]string{}
	}
	if old, ok := a.planSeen[m.Guid]; ok && old == m.Plans {
		return
	}
	a.planSeen[m.Guid] = m.Plans
	keep, news := map[model.Plan]bool{}, 0
	for i, c := range strings.Split(m.Plans, ",") {
		if c == "" || i >= maxPlans || len(c) > planSize {
			continue
		}
		l, err := readPlans(model.PlanCode + c)
		if err != nil {
			continue
		}
		p := l[0]
		keep[p] = true
		if f := a.plans.Mine; f != nil && f.Plan == p {
			continue
		}
		if a.receivePlan(p, "srs", m.Name(), m.Guid) {
			news++
			a.logLine("info", "Plan de vol reçu de "+m.Name()+" : "+p.Call+", "+p.Line()+".", "")
		}
	}
	n := len(a.plans.Got)
	a.plans.Got = slices.DeleteFunc(a.plans.Got, func(f *model.Filed) bool { return f.Src == "srs" && f.Guid == m.Guid && !keep[f.Plan] })
	if news > 0 || len(a.plans.Got) != n {
		a.savePlans()
	}
}

// planCmd runs a request from the page (lock held).
func (a *App) planCmd(arg string) (string, error) {
	var c struct {
		Do, ID, Text string
		Plan         model.Plan
	}
	if json.Unmarshal([]byte(arg), &c) != nil {
		return "", errors.New("demande illisible")
	}
	defer a.apply()
	switch c.Do {
	case "file":
		p, err := c.Plan.Normal()
		if err != nil {
			return "", err
		}
		a.plans.Mine = &model.Filed{ID: newPlanID(), Src: "ici", At: time.Now(), Plan: p}
		a.cfg.PlanDest, a.cfg.PlanLevel = "", 0 // settings from before 0.29.0
		a.save()
		a.savePlans()
		a.logLine("info", "Plan de vol déposé : "+p.Call+", "+p.Line()+".", "")
		if a.sh != nil && !a.sh.active() && a.sh.vote.Lead != "" {
			return "Plan déposé et envoyé à " + a.sh.vote.Lead + ", qui contrôle.", nil
		}
		return "Plan déposé auprès du contrôle.", nil
	case "withdraw":
		a.plans.Mine = nil
		a.cfg.PlanDest, a.cfg.PlanLevel = "", 0
		a.save()
		a.savePlans()
		return "Ton plan est retiré.", nil
	case "import":
		l, err := readPlans(c.Text)
		if err != nil {
			return "", err
		}
		var names []string
		for _, p := range l {
			a.receivePlan(p, "fichier", "", "")
			names = append(names, p.Call)
		}
		a.savePlans()
		return "Plan ajouté : " + strings.Join(names, ", ") + ".", nil
	case "drop":
		a.plans.Got = slices.DeleteFunc(a.plans.Got, func(f *model.Filed) bool { return f.ID == c.ID })
		a.savePlans()
		return "Plan supprimé.", nil
	}
	return "", errors.New("demande inconnue")
}

type planData struct {
	Maps map[string]map[string][2]float64 `json:"maps"`
	Seed model.Plan                       `json:"seed"`
	App  bool                             `json:"app"`
}

func planMaps() map[string]map[string][2]float64 {
	m := map[string]map[string][2]float64{}
	for _, f := range geo.Fields {
		if m[f.Map] == nil {
			m[f.Map] = map[string][2]float64{}
		}
		m[f.Map][f.Name] = [2]float64{math.Round(f.Lat*100) / 100, math.Round(f.Lon*100) / 100}
	}
	return m
}

// planPage prepares the page, for Ogma or as a standalone form for friends.
func (a *App) planPage(app bool) []byte {
	a.mu.Lock()
	d := planData{App: app, Maps: planMaps(), Seed: model.Plan{Map: a.e.F.Map, Dep: a.e.F.Main().Name, N: 1, Rules: "VFR"}}
	m := a.plans.Mine
	if m != nil {
		d.Seed = m.Plan
	}
	if app && m == nil {
		d.Seed.Call, d.Seed.Pilot = a.cfg.Callsign, a.cfg.Pilot
		if d.Seed.Pilot == "" {
			d.Seed.Pilot = a.player
		}
		if a.plane != "" {
			d.Seed.Plane = traffic.PlaneName(a.plane)
		}
		if n := a.e.Plans.Plan; n.File == nil && n.Dest != nil {
			d.Seed.Dest, d.Seed.Level, d.Seed.Rules = n.Dest.Name, n.Level, "IFR"
		}
	}
	a.mu.Unlock()
	if !app { // nothing personal: only what the mission has in common
		s := d.Seed
		d.Seed = model.Plan{Map: s.Map, Dep: s.Dep, Dest: s.Dest, Off: s.Off, Task: s.Task, N: 1, Rules: s.Rules}
	}
	b, _ := json.Marshal(d) // escapes < and >: safe in the page
	return []byte(strings.Replace(string(assets.Plan), "/*DONNEES*/null", string(b), 1))
}

func (a *App) planView() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	type row struct {
		model.Filed        // a copy: the page is written without the lock
		Line        string `json:"line"`
		Code        string `json:"code"`
	}
	got := []row{}
	for _, f := range a.plans.Got {
		got = append(got, row{*f, f.Plan.Line(), f.Plan.Code()})
	}
	v := map[string]any{"got": got, "shared": a.sh != nil, "mates": 0, "lead": ""}
	if f := a.plans.Mine; f != nil {
		v["mine"] = row{*f, f.Plan.Line(), f.Plan.Code()}
	}
	if a.sh != nil {
		l, _ := a.sh.mates(time.Now())
		v["mates"], v["lead"] = len(l), a.sh.vote.Lead
	}
	return v
}
