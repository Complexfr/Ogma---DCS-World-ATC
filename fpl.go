package main

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Filed flight plans: filled in within Ogma, received as a file or a code, or sent
// by another Ogma through the SRS server.

//go:embed assets/plan.html
var planHTML []byte

const (
	planTag  = "Ogma, plan de vol"
	planCode = "OGMA-PLAN:"
	maxPlans = 60
	planSize = 6000 // maximum plan code length
	planLife = 18 * time.Hour
)

type Plan struct {
	Ogma  string `json:"ogma,omitempty"`
	Call  string `json:"call"`  // callsign
	Pilot string `json:"pilot"` // name in DCS or SRS
	Plane string `json:"plane"`
	N     int    `json:"n"`     // number of aircraft
	Rules string `json:"rules"` // "VFR" or "IFR"
	Map   string `json:"map"`
	Dep   string `json:"dep"`
	Dest  string `json:"dest"`
	Alt   string `json:"alt"` // alternate
	Route string `json:"route"`
	Off   string `json:"off"`   // departure time, mission time
	Level int    `json:"level"` // feet
	Speed int    `json:"speed"` // knots
	EET   int    `json:"eet"`   // planned duration, minutes
	Fuel  int    `json:"fuel"`  // endurance, minutes
	Souls int    `json:"souls"`
	Task  string `json:"task"` // mission
	Notes string `json:"notes"`
}

// filed is a plan kept by Ogma, with its life cycle.
type filed struct {
	ID   string    `json:"id"`
	Src  string    `json:"src"`  // "ici", "fichier" or "srs"
	From string    `json:"from"` // who sent it
	Guid string    `json:"-"`
	At   time.Time `json:"at"`
	Plan Plan      `json:"plan"`

	Told   bool   `json:"told"`   // ATC acknowledged it
	Active string `json:"active"` // take-off time
	Closed string `json:"closed"` // closing time
}

type planBook struct {
	Mine *filed   `json:"mine"`
	Got  []*filed `json:"got"`
}

var reHHMM = regexp.MustCompile(`^([01]?\d|2[0-3])[:hH]([0-5]\d)$`)

// normal cleans up a plan and rejects incomplete ones.
func (p Plan) normal() (Plan, error) {
	p.Ogma = ""
	p.Call, p.Pilot, p.Plane = plainName(p.Call, 24), plainName(p.Pilot, 40), plainName(p.Plane, 32)
	p.Dep, p.Dest, p.Alt, p.Map = plainName(p.Dep, 40), plainName(p.Dest, 40), plainName(p.Alt, 40), plainName(p.Map, 40)
	p.Route, p.Task, p.Notes = plainName(p.Route, 300), plainName(p.Task, 80), plainName(p.Notes, 400)
	if p.Rules = strings.ToUpper(p.Rules); p.Rules != "IFR" {
		p.Rules = "VFR"
	}
	between := func(v *int, lo, hi int) { *v = min(max(*v, lo), hi) }
	between(&p.N, 1, 16)
	between(&p.Level, 0, 60000)
	between(&p.Speed, 0, 1500)
	between(&p.EET, 0, 1440)
	between(&p.Fuel, 0, 1440)
	between(&p.Souls, 0, 500)
	if m := reHHMM.FindStringSubmatch(strings.TrimSpace(p.Off)); m != nil {
		p.Off = fmt.Sprintf("%02s:%s", m[1], m[2])
		if len(m[1]) == 1 {
			p.Off = "0" + m[1] + ":" + m[2]
		}
	} else {
		p.Off = ""
	}
	known := slices.ContainsFunc(fields, func(f *Airfield) bool { return f.Map == p.Map })
	switch {
	case p.Call == "":
		return p, errors.New("il manque l'indicatif")
	case !known:
		return p, errors.New("il manque la carte")
	case p.Dep == "" && p.Dest == "":
		return p, errors.New("il manque le départ ou la destination")
	}
	return p, nil
}

func (p Plan) code() string {
	b, _ := json.Marshal(p)
	return planCode + base64.RawURLEncoding.EncodeToString(b)
}

var rePlanCode = regexp.MustCompile(planCode + `([A-Za-z0-9_-]+)`)

// readPlans finds the plans in a file or pasted text.
func readPlans(text string) (l []Plan, err error) {
	if len(text) > 1<<18 {
		return nil, errors.New("ce fichier est trop gros")
	}
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	add := func(b []byte) {
		var p Plan
		if json.Unmarshal(b, &p) != nil {
			err = errors.New("ce plan de vol est illisible")
			return
		}
		n, e := p.normal()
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

func (p Plan) line() string {
	l := []string{p.Rules}
	switch {
	case p.Dep != "" && p.Dest != "":
		l = append(l, p.Dep+" vers "+p.Dest)
	case p.Dest != "":
		l = append(l, "vers "+p.Dest)
	default:
		l = append(l, "de "+p.Dep)
	}
	if p.Level > 0 {
		l = append(l, fmt.Sprintf("%d ft", p.Level))
	}
	if p.Off != "" {
		l = append(l, "départ "+strings.Replace(p.Off, ":", "h", 1))
	}
	if p.Plane != "" {
		n := p.Plane
		if p.N > 1 {
			n = fmt.Sprintf("%d %s", p.N, n)
		}
		l = append(l, n)
	}
	return strings.Join(l, " · ")
}

func newPlanID() string { return fmt.Sprintf("%08x", rand.Uint32()) }

func (a *App) loadPlans() {
	b, err := os.ReadFile(filepath.Join(a.dir, "plans.json"))
	if err != nil || json.Unmarshal(b, &a.plans) != nil {
		a.plans = planBook{}
		return
	}
	ok := func(f *filed) bool {
		if f == nil || time.Since(f.At) > planLife {
			return false
		}
		n, err := f.Plan.normal()
		f.Plan = n
		return err == nil
	}
	if !ok(a.plans.Mine) {
		a.plans.Mine = nil
	}
	a.plans.Got = slices.DeleteFunc(a.plans.Got, func(f *filed) bool { return !ok(f) })
}

func (a *App) savePlans() {
	b, _ := json.Marshal(a.plans)
	replaceFile(filepath.Join(a.dir, "plans.json"), b)
}

// flightPlan converts a filed plan for the engine.
func (a *App) enginePlan(f *filed) FlightPlan {
	return FlightPlan{Dest: fieldNamed(f.Plan.Map, f.Plan.Dest), Level: f.Plan.Level, File: f, Save: a.savePlans}
}

// planOf finds the plan received from a player, by name or callsign.
func (b *planBook) planOf(m string, names []string) *filed {
	for _, by := range []func(Plan) string{func(p Plan) string { return p.Pilot }, func(p Plan) string { return p.Call }} {
		for _, f := range b.Got {
			k := radioName(by(f.Plan))
			if f.Plan.Map == m && len(k) > 2 && slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(radioName(n), k) }) {
				return f
			}
		}
	}
	return nil
}

// receive stores a plan from elsewhere. True if it is new.
func (a *App) receivePlan(p Plan, src, from, guid string) bool {
	b := &a.plans
	for _, f := range b.Got {
		if f.Plan == p {
			if src == "srs" && f.Src == "srs" {
				f.Guid = guid
			}
			return false
		}
	}
	n := &filed{ID: newPlanID(), Src: src, From: from, Guid: guid, At: time.Now(), Plan: p}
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
	add := func(f *filed) {
		if c := strings.TrimPrefix(f.Plan.code(), planCode); len(c) < planSize && n+len(c) < 40000 {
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
func (a *App) planHear(m mate) {
	if a.planSeen == nil {
		a.planSeen = map[string]string{}
	}
	if old, ok := a.planSeen[m.guid]; ok && old == m.plans {
		return
	}
	a.planSeen[m.guid] = m.plans
	keep, news := map[Plan]bool{}, 0
	for i, c := range strings.Split(m.plans, ",") {
		if c == "" || i >= maxPlans || len(c) > planSize {
			continue
		}
		l, err := readPlans(planCode + c)
		if err != nil {
			continue
		}
		p := l[0]
		keep[p] = true
		if f := a.plans.Mine; f != nil && f.Plan == p {
			continue
		}
		if a.receivePlan(p, "srs", m.name(), m.guid) {
			news++
			a.logLine("info", "Plan de vol reçu de "+m.name()+" : "+p.Call+", "+p.line()+".", "")
		}
	}
	n := len(a.plans.Got)
	a.plans.Got = slices.DeleteFunc(a.plans.Got, func(f *filed) bool { return f.Src == "srs" && f.Guid == m.guid && !keep[f.Plan] })
	if news > 0 || len(a.plans.Got) != n {
		a.savePlans()
	}
}

// planCmd runs a request from the page (lock held).
func (a *App) planCmd(arg string) (string, error) {
	var c struct {
		Do, ID, Text string
		Plan         Plan
	}
	if json.Unmarshal([]byte(arg), &c) != nil {
		return "", errors.New("demande illisible")
	}
	defer a.apply()
	switch c.Do {
	case "file":
		p, err := c.Plan.normal()
		if err != nil {
			return "", err
		}
		a.plans.Mine = &filed{ID: newPlanID(), Src: "ici", At: time.Now(), Plan: p}
		a.cfg.PlanDest, a.cfg.PlanLevel = "", 0 // settings from before 0.29.0
		a.save()
		a.savePlans()
		a.logLine("info", "Plan de vol déposé : "+p.Call+", "+p.line()+".", "")
		if a.sh != nil && !a.sh.active() && a.sh.vote.lead != "" {
			return "Plan déposé et envoyé à " + a.sh.vote.lead + ", qui contrôle.", nil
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
		a.plans.Got = slices.DeleteFunc(a.plans.Got, func(f *filed) bool { return f.ID == c.ID })
		a.savePlans()
		return "Plan supprimé.", nil
	}
	return "", errors.New("demande inconnue")
}

type planData struct {
	Maps map[string]map[string][2]float64 `json:"maps"`
	Seed Plan                             `json:"seed"`
	App  bool                             `json:"app"`
}

func planMaps() map[string]map[string][2]float64 {
	m := map[string]map[string][2]float64{}
	for _, f := range fields {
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
	d := planData{App: app, Maps: planMaps(), Seed: Plan{Map: a.e.F.Map, Dep: a.e.F.main().Name, N: 1, Rules: "VFR"}}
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
			d.Seed.Plane = planeName(a.plane)
		}
		if n := a.e.Plan; n.File == nil && n.Dest != nil {
			d.Seed.Dest, d.Seed.Level, d.Seed.Rules = n.Dest.Name, n.Level, "IFR"
		}
	}
	a.mu.Unlock()
	if !app { // nothing personal: only what the mission has in common
		s := d.Seed
		d.Seed = Plan{Map: s.Map, Dep: s.Dep, Dest: s.Dest, Off: s.Off, Task: s.Task, N: 1, Rules: s.Rules}
	}
	b, _ := json.Marshal(d) // escapes < and >: safe in the page
	return []byte(strings.Replace(string(planHTML), "/*DONNEES*/null", string(b), 1))
}

func (a *App) planView() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	type row struct {
		*filed
		Line string `json:"line"`
		Code string `json:"code"`
	}
	got := []row{}
	for _, f := range a.plans.Got {
		got = append(got, row{f, f.Plan.line(), f.Plan.code()})
	}
	v := map[string]any{"got": got, "shared": a.sh != nil, "mates": 0, "lead": ""}
	if f := a.plans.Mine; f != nil {
		v["mine"] = row{f, f.Plan.line(), f.Plan.code()}
	}
	if a.sh != nil {
		l, _ := a.sh.mates(time.Now())
		v["mates"], v["lead"] = len(l), a.sh.vote.lead
	}
	return v
}

// hhmm is the mission time, as spoken and as written.
func (e *Engine) hhmm() (said, text string) {
	t := e.clock(e.Now())
	return fmt.Sprintf("%02d%02d", t.Hour(), t.Minute()), fmt.Sprintf("%02d:%02d", t.Hour(), t.Minute())
}
