package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/mission"
	"ogma/internal/adapter/store"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Campaign: missions that follow one another. The result of one changes the next:
// enemy strength, departure airfield, remaining aircraft, front line. Ogma writes
// each mission, watches the flight and suggests a result; the pilot confirms it.

const (
	cpDefend = "defense"
	cpPatrol = "patrouille"
	cpStrike = "frappe"
	cpFerry  = "convoyage"

	cpOK      = "ok"
	cpPartial = "partiel"
	cpFail    = "echec"
)

type campAsk struct {
	Map, Base, Plane, Side string
	Seats, Level, Len      int
}

// campSeen is what Ogma saw during the flight.
type campSeen struct {
	Flown   bool   `json:"flown"`
	Kills   int    `json:"kills"`
	Targets int    `json:"targets"`
	Landed  string `json:"landed"`
	Lost    bool   `json:"lost"`
}

type campMission struct {
	N     int      `json:"n"`
	Kind  string   `json:"kind"`
	From  string   `json:"from"`
	To    string   `json:"to"`
	Foes  int      `json:"foes"`
	Foe   string   `json:"foe"`
	Az    float64  `json:"az"` // true heading towards the enemy
	Dist  float64  `json:"dist"`
	Why   string   `json:"why"` // consequence of the previous mission
	Time  string   `json:"time"`
	Sky   int      `json:"sky"`
	Made  bool     `json:"made"`
	Path  string   `json:"path"`
	Brief string   `json:"brief"`
	Lat   float64  `json:"lat"` // enemy column
	Lon   float64  `json:"lon"`
	Seen  campSeen `json:"seen"`
}

type campPast struct {
	N      int      `json:"n"`
	Kind   string   `json:"kind"`
	From   string   `json:"from"`
	To     string   `json:"to"`
	Result string   `json:"result"`
	Seen   campSeen `json:"seen"`
	Front  int      `json:"front"`
}

type Campaign struct {
	ID    string      `json:"id"`
	Ask   campAsk     `json:"ask"`
	Base  string      `json:"base"`  // current airfield
	Az    float64     `json:"az"`    // direction of the enemy
	Front int         `json:"front"` // 0: all is lost, 100: all is won
	Jets  int         `json:"jets"`
	Cut   int         `json:"cut"`   // enemy aircraft grounded by the strikes
	Hurt  bool        `json:"hurt"`  // airfield hit by the last raid
	Moved int         `json:"moved"` // -1 fallen back, 1 moved forward
	Next  campMission `json:"next"`
	Past  []campPast  `json:"past"`
	End   string      `json:"end"` // "", "gagnee", "perdue", "nulle"

	path  string
	watch campWatch
}

func loadCampaign(dir string) *Campaign {
	c := &Campaign{path: store.DataPath(dir, "campaign.json")}
	if b, err := os.ReadFile(c.path); err == nil && json.Unmarshal(b, c) != nil {
		*c = Campaign{path: c.path}
	}
	return c
}

func (c *Campaign) save() {
	b, _ := json.Marshal(c)
	if err := store.ReplaceFile(c.path, b); err != nil {
		log.Print("campaign: ", err)
	}
}

func (c *Campaign) on() bool { return c.ID != "" && c.End == "" }

// tag marks the units of the current mission.
func (c *Campaign) tag() string { return fmt.Sprintf("OG%s.%d", c.ID, c.Next.N) }

// dice draws a number that depends only on the campaign and the mission.
func (c *Campaign) dice(what string, n int) int {
	return phrase.Hash(fmt.Sprint(c.ID, c.Next.N, what)) % n
}

// ---- Geography -----------------------------------------------------------------

// campFields returns the airfields where the aircraft can land and park.
func campFields(m, plane string) (l []*geo.Airfield) {
	t := mission.MizAll().Maps[m]
	p := mission.MizAll().Plane(plane)
	if t == nil || p == nil {
		return
	}
	for _, f := range geo.Fields {
		if g := t.Air[f.Name]; f.Map == m && g != nil && len(g.P) >= 6 && (p.Helo || f.Length >= 1700) {
			l = append(l, f)
		}
	}
	return
}

// sector counts or picks the airfields around a direction.
func sector(l []*geo.Airfield, from *geo.Airfield, az, half, lo, hi float64) (out []*geo.Airfield) {
	for _, f := range l {
		v := from.Local(f.Lat, f.Lon)
		if d := v.Len() / geo.Nm; f.Main() != from.Main() && d >= lo && d <= hi && math.Abs(geo.AngDiff(v.Hdg(), az)) <= half {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b *geo.Airfield) int {
		return int(from.Local(a.Lat, a.Lon).Len() - from.Local(b.Lat, b.Lon).Len())
	})
	return
}

func newCampaign(path string, q campAsk) (*Campaign, error) {
	l := campFields(q.Map, q.Plane)
	i := slices.IndexFunc(l, func(f *geo.Airfield) bool { return f.Name == q.Base })
	if i < 0 {
		return nil, errors.New("Choisis un aérodrome avec assez de places et une piste assez longue pour cet avion.")
	}
	if p := mission.MizAll().Plane(q.Plane); p == nil || !p.Fly {
		return nil, errors.New("Avion inconnu.")
	}
	if q.Side != "red" {
		q.Side = "blue"
	}
	q.Seats, q.Level, q.Len = mission.InRange(q.Seats, 1, 8, 1), max(0, min(q.Level, 2)), mission.InRange(q.Len, 3, 12, 6)
	b := make([]byte, 2)
	rand.Read(b)
	c := &Campaign{path: path, ID: hex.EncodeToString(b), Ask: q, Base: q.Base, Front: 55 - 5*q.Level, Jets: 5 - q.Level, Past: []campPast{}}
	// The enemy holds the side with the most airfields.
	best := -1
	for az := 0; az < 360; az += 30 {
		if n := len(sector(l, l[i], float64(az), 45, 20, 160))*10 + phrase.Hash(c.ID+fmt.Sprint(az))%10; n > best {
			best, c.Az = n, float64(az)
		}
	}
	c.plan("")
	return c, nil
}

// ---- Next mission -------------------------------------------------------------

// campFoes: from oldest to most modern, depending on the level.
func (c *Campaign) foe() string {
	if c.Ask.Map == "Normandie" || c.Ask.Map == "La Manche" {
		return map[string]string{"blue": "Bf-109K-4", "red": "P-51D"}[c.Ask.Side]
	}
	return map[string][]string{"blue": {"MiG-21Bis", "MiG-29S", "Su-27"}, "red": {"F-5E-3", "F-16C_50", "F-15C"}}[c.Ask.Side][c.Ask.Level]
}

// plan decides the next mission from the situation.
func (c *Campaign) plan(why string) {
	l := campFields(c.Ask.Map, c.Ask.Plane)
	base := l[max(0, slices.IndexFunc(l, func(f *geo.Airfield) bool { return f.Name == c.Base }))]
	n := c.Next.N + 1
	c.Next = campMission{N: n, From: c.Base, To: c.Base, Why: why, Foe: c.foe()}
	m := &c.Next
	m.Time = []string{"07:30", "10:00", "14:00", "17:30"}[c.dice("heure", 4)]
	m.Sky = c.dice("ciel", 4)
	back := func(az float64) *geo.Airfield {
		if x := sector(l, base, az, 80, 15, 130); len(x) > 0 {
			return x[0]
		}
		return nil
	}
	if to := back(c.Az + 180); c.Front <= 32 && c.Moved >= 0 && to != nil && n > 1 {
		m.Kind, m.To = cpFerry, to.Name
		c.Moved = -1
		return
	}
	if to := back(c.Az); c.Front >= 70 && c.Moved <= 0 && to != nil && n > 1 {
		m.Kind, m.To = cpFerry, to.Name
		c.Moved = 1
		return
	}
	// Never the same one twice in a row.
	kinds := []string{cpPatrol, cpStrike, cpDefend}
	m.Kind = kinds[(n-1+phrase.Hash(c.ID)%3)%3]
	if len(c.Past) > 0 && c.Past[len(c.Past)-1].Kind == m.Kind {
		m.Kind = kinds[(slices.Index(kinds, m.Kind)+1)%3]
	}
	if c.Hurt { // the airfield is hit: depart from the neighbouring one
		if x := sector(l, base, c.Az+180, 180, 5, 80); len(x) > 0 {
			m.From, m.To = x[0].Name, x[0].Name
		}
		c.Hurt = false
	}
	m.Az = geo.Norm360(c.Az + float64(c.dice("cap", 50)-25))
	m.Foes = max(1, min(6, 1+c.Ask.Level+(c.Ask.Seats-1)/2+map[bool]int{true: 1}[c.Front < 40]-c.Cut))
	switch m.Kind {
	case cpDefend:
		m.Dist = 80
	case cpPatrol:
		m.Dist = 50 + float64(c.dice("distance", 3)*5)
	case cpStrike:
		m.Dist = 30 + float64(c.dice("distance", 4)*5)
		m.Foes = max(0, min(4, m.Foes-1))
		if m.Sky == 3 {
			m.Sky = 1 // the target has to be visible
		}
	}
	c.Cut = 0
}

// ask translates the mission into mission maker settings.
func (c *Campaign) ask() mission.Ask {
	m := &c.Next
	day := map[bool]string{true: "1944-06-10", false: "2016-06-21"}[c.Ask.Map == "Normandie" || c.Ask.Map == "La Manche"]
	d, _ := time.Parse("2006-01-02", day)
	q := mission.Ask{Name: fmt.Sprintf("Campagne %s %d", c.ID, m.N), Map: c.Ask.Map, From: m.From, To: m.To, Plane: c.Ask.Plane, Side: c.Ask.Side, Seats: c.Ask.Seats, Host: c.Ask.Seats > 1,
		Start: "froid", Fuel: 100, Alt: 15000, Call: 4, CallN: 1, Date: d.AddDate(0, 0, 2*(m.N-1)).Format("2006-01-02"), Time: m.Time, Vis: 80, Temp: 18, QNH: 1013,
		Kind: "mixte", Every: 6, Arr: 1, Dep: 1, Awacs: true, AwacsCall: 2, Tag: c.tag()}
	if c.Ask.Map == "Normandie" || c.Ask.Map == "La Manche" {
		q.Kind = "ancien"
	}
	w := func(dir, kt float64) {
		q.Wind = [3]mission.MizWind{{Dir: dir, Kt: kt}, {Dir: dir + 10, Kt: kt * 1.8}, {Dir: dir + 20, Kt: kt * 3}}
	}
	dir := float64(c.dice("vent", 36) * 10)
	switch m.Sky {
	case 0:
		w(dir, 5)
	case 1:
		q.Cloud, q.Base, q.QNH = "Preset2", 5000, 1016
		w(dir, 8)
	case 2:
		q.Cloud, q.Base, q.QNH, q.Temp, q.Vis = "Preset13", 6000, 1008, 14, 30
		w(dir, 12)
	case 3:
		q.Cloud, q.Base, q.QNH, q.Temp, q.Vis, q.Turb = "RainyPreset1", 2500, 999, 10, 6, 5
		w(dir, 15)
	}
	if m.Foes > 0 {
		q.Foes, q.Foe, q.FoeAz, q.FoeDist, q.FoeAlt = m.Foes, m.Foe, m.Az, m.Dist, 20000
		q.FoeArmed, q.FoeCum, q.Skill = true, m.Kind == cpDefend, mission.MizSkills[c.Ask.Level]
	}
	if m.Kind == cpStrike {
		q.Range, q.RangeDist, q.Strike = true, m.Dist, &mission.Strike{Az: m.Az}
		q.FoeDist = m.Dist + 30
	}
	return q
}

// target finds flat ground for the column; failing that, the strike becomes a
// patrol.
func (c *Campaign) target() mission.Ask {
	if c.Next.Kind != cpStrike {
		return c.ask()
	}
	az, dist := c.Next.Az, c.Next.Dist
	for _, d := range []float64{0, 60, -60, 120, -120, 180} {
		for _, k := range []float64{dist, 45, 30} {
			c.Next.Az, c.Next.Dist = geo.Norm360(az+d), k
			q := c.ask()
			if _, _, _, err := mission.Make(q, func(s string) string { return s }); err == nil && q.Strike.Done {
				return q
			}
		}
	}
	c.Next.Kind, c.Next.Az, c.Next.Dist, c.Next.Foes = cpPatrol, az, 55, max(1, c.Next.Foes)
	return c.ask()
}

// ---- Result -------------------------------------------------------------------

// guess suggests a result; empty: not enough seen.
func (m *campMission) guess() string {
	s := m.Seen
	if !s.Flown {
		return ""
	}
	home := s.Landed != ""
	switch m.Kind {
	case cpFerry:
		switch {
		case s.Landed == m.To:
			return cpOK
		case s.Lost:
			return cpFail
		case home:
			return cpPartial
		}
	case cpStrike:
		switch {
		case s.Targets >= 4 && !s.Lost:
			return cpOK
		case s.Targets > 0:
			return cpPartial
		case s.Lost || home:
			return cpFail
		}
	default:
		switch {
		case s.Kills >= m.Foes && !s.Lost:
			return cpOK
		case s.Kills > 0:
			return cpPartial
		case s.Lost || home:
			return cpFail
		}
	}
	return ""
}

// settle applies the confirmed result and prepares what comes next.
func (c *Campaign) settle(result string) error {
	if !c.on() || !slices.Contains([]string{cpOK, cpPartial, cpFail}, result) {
		return errors.New("Aucune mission à valider.")
	}
	m := c.Next
	d := map[string]int{cpOK: 13, cpPartial: 1, cpFail: -13}[result]
	why := ""
	if m.Seen.Lost {
		c.Jets--
		d -= 3
	}
	switch m.Kind {
	case cpStrike:
		if result == cpOK {
			c.Cut, why = 1, "La colonne est détruite : l'ennemi manque de carburant et engage moins d'avions."
		} else if result == cpFail {
			why = "La colonne est passée : l'ennemi avance."
		}
	case cpDefend:
		if result == cpFail {
			c.Hurt, why = true, "Le raid a touché le terrain : la prochaine mission part du terrain voisin."
		} else if result == cpOK {
			why = "Le raid est repoussé, le terrain est intact."
		}
	case cpPatrol:
		if result == cpOK {
			why = "Le ciel est dégagé : le front avance."
		} else if result == cpFail {
			why = "L'ennemi garde le ciel : le front recule."
		}
	case cpFerry:
		d = map[string]int{cpOK: 5, cpPartial: 0, cpFail: -6}[result]
		if result == cpOK {
			c.Base, why = m.To, "L'escadrille opère maintenant depuis son nouveau terrain."
		} else {
			why = "Le déménagement a échoué : l'escadrille reste où elle est."
		}
	}
	c.Front = max(0, min(100, c.Front+d))
	c.Past = append(c.Past, campPast{m.N, m.Kind, m.From, m.To, result, m.Seen, c.Front})
	switch last := m.N >= c.Ask.Len; {
	case c.Jets <= 0 || c.Front <= 5 || last && c.Front <= 40:
		c.End = "perdue"
	case c.Front >= 95 || last && c.Front >= 60:
		c.End = "gagnee"
	case last:
		c.End = "nulle"
	default:
		c.plan(why)
	}
	c.watch = campWatch{}
	c.save()
	return nil
}

// ---- Flight in progress ------------------------------------------------------------------

// campWatch tracks the mission's units. A unit that disappears while DCS still
// shows the others is destroyed.
type campWatch struct {
	seen  map[string]time.Time // last time each unit was seen
	near  map[string]bool      // close enough to the player to still be exported
	ownAt time.Time
	air   bool // airborne at the last measurement
	upAt  time.Time
	gndAt time.Time
	told  string
	brief bool
}

const campGone = 20 * time.Second

// campTick watches the mission, once per second (lock held).
func (a *App) campTick(now time.Time) {
	c := a.camp
	if c == nil {
		return
	}
	a.e.Camp = nil
	if !c.on() || !c.Next.Made || a.cfg.Source != "dcs" {
		return
	}
	w, m, tag, tr := &c.watch, &c.Next, c.tag(), a.e.Tr
	if w.seen == nil {
		w.seen, w.near = map[string]time.Time{}, map[string]bool{}
	}
	var last time.Time // last picture of the world
	here := 0
	o := tr.Own
	for _, l := range []map[string]*traffic.Track{tr.Others, tr.Ships} {
		for _, t := range l {
			if t.Seen.After(last) {
				last = t.Seen
			}
			if !strings.Contains(t.Pilot, tag+"-") {
				continue
			}
			here++
			if old := w.seen[t.Pilot]; !old.IsZero() && t.Seen.Sub(old) > campGone {
				// Back again: the mission was restarted.
				*w = campWatch{seen: map[string]time.Time{}, near: map[string]bool{}}
				m.Seen = campSeen{}
			}
			w.seen[t.Pilot] = t.Seen
			w.near[t.Pilot] = !t.Land || o != nil && t.Pos.Sub(o.Pos).Len() < 45*geo.Nm
		}
	}
	if len(w.seen) == 0 {
		return // another mission
	}
	live := now.Sub(last) < 4*time.Second && (here > 0 || o != nil)
	was := m.Seen
	if o != nil {
		w.ownAt = now
		if w.air = !o.Ground; w.air {
			if w.upAt.IsZero() {
				w.upAt = now
			}
			w.gndAt = time.Time{}
			if now.Sub(w.upAt) > 20*time.Second {
				m.Seen.Flown, m.Seen.Lost, m.Seen.Landed = true, false, ""
			}
		} else if m.Seen.Flown && o.GS < 30 {
			if w.gndAt.IsZero() {
				w.gndAt = now
			}
			if now.Sub(w.gndAt) > 5*time.Second && m.Seen.Landed == "" {
				lat, lon := a.e.F.Geo(o.Pos)
				if f, d := geo.NearestMap(lat, lon, a.e.Theatre.Map, a.e.F.Map); f != nil && d < 3*geo.Nm {
					m.Seen.Landed = f.Name
				}
			}
			w.upAt = time.Time{}
		}
	} else if live && w.air && m.Seen.Flown && now.Sub(w.ownAt) > 12*time.Second {
		m.Seen.Lost, w.air = true, false
	}
	if live && m.Seen.Flown {
		m.Seen.Kills, m.Seen.Targets = 0, 0
		for n, at := range w.seen {
			if now.Sub(at) < campGone || !w.near[n] {
				continue
			}
			if strings.HasPrefix(n, "Hostile ") {
				m.Seen.Kills++
			} else if strings.HasPrefix(n, "Target ") {
				m.Seen.Targets++
			}
		}
	}
	if m.Seen != was {
		c.save()
	}
	order := *m
	a.e.Camp = func(e *desk.State, bears func(geo.Vec) string) string { return campOrder(e, &order, bears) }
	a.campRadio(m, w, now)
}

// campOrder is the mission told by the AWACS, seen from the aircraft asking for it.
func campOrder(e *desk.State, m *campMission, bears func(geo.Vec) string) string {
	if e.Tr.Own == nil {
		return ""
	}
	return campText(e, m, bears)
}

// campText tells the mission; where locates a point for the listener.
func campText(e *desk.State, m *campMission, where func(geo.Vec) string) string {
	from := geo.FieldNamed(e.F.Map, m.From)
	if from == nil {
		return ""
	}
	at := e.FieldPos(from).Add(geo.DirVec(m.Az).Mul(m.Dist * geo.Nm))
	bogeys := fmt.Sprintf("%d hostile fighters", m.Foes)
	if m.Foes == 1 {
		bogeys = "1 hostile fighter"
	}
	switch m.Kind {
	case cpDefend:
		return bogeys + " inbound to " + m.From + ", " + where(at) + ", intercept"
	case cpPatrol:
		return bogeys + " on patrol, " + where(at) + ", clear the area"
	case cpStrike:
		return "enemy column, 6 vehicles, " + where(e.F.Local(m.Lat, m.Lon)) + ", destroy the column"
	}
	if to := geo.FieldNamed(e.F.Map, m.To); to != nil {
		return "move your aircraft to " + m.To + ", " + where(e.FieldPos(to))
	}
	return ""
}

// campSpoken is the briefing to listen to on the page, seen from the departure airfield.
func (a *App) campSpoken(m *campMission) string {
	from := geo.FieldNamed(a.camp.Ask.Map, m.From)
	if from == nil {
		return ""
	}
	e := atc.New(from)
	e.French = a.e.French
	s := campText(e.State, m, func(v geo.Vec) string {
		v = v.Sub(e.F.Center())
		return "heading " + e.Mag(v.Hdg()) + ", " + phrase.Miles(v.Len())
	})
	return e.InFrench(station.Awacs, "tasking, "+s, "")
}

// campRadio announces the steps: the AWACS in flight, tower on the ground.
func (a *App) campRadio(m *campMission, w *campWatch, now time.Time) {
	e, o := a.e, a.e.Tr.Own
	if o == nil || !m.Seen.Flown {
		return
	}
	if m.Seen.Landed != "" && w.told != "sol" {
		g := m.guess()
		if g == "" {
			return
		}
		w.told = "sol"
		p := a.own()
		say := map[string]string{cpOK: "mission accomplished", cpPartial: "mission partly accomplished", cpFail: "mission not accomplished"}[g]
		if m.Kind == cpStrike {
			say += fmt.Sprintf(", %d of 6 vehicles destroyed", m.Seen.Targets)
		} else if m.Foes > 0 {
			say += fmt.Sprintf(", %d of %d hostile fighters destroyed", m.Seen.Kills, m.Foes)
		}
		q := *p
		if q.Svc != station.Ground && q.Svc != station.Approach {
			q.Svc = station.Tower
		}
		e.Banter.Talks = append(e.Banter.Talks, &model.Talk{F: e.F, Svc: q.Svc, At: now.Add(15 * time.Second), Lines: []model.Line{e.Banter.LineOf(q.Svc, e.F.Name+" "+station.Names[q.Svc], p.Callsign, p.Callsign+", message from operations, "+say+", welcome back", false, e.SeatVoice(&q))}})
		return
	}
	done := m.Kind == cpStrike && m.Seen.Targets >= 6 || m.Kind != cpFerry && m.Kind != cpStrike && m.Seen.Kills >= m.Foes
	if done && !o.Ground && w.told == "" {
		w.told = "vol"
		what := "all hostile fighters destroyed"
		if m.Kind == cpStrike {
			what = "enemy column destroyed"
		}
		e.Tasks.CampSay = what + ", mission accomplished, return to " + m.To
	}
}

// ---- Page --------------------------------------------------------------------------

func (a *App) campView() map[string]any {
	c := a.camp
	v := map[string]any{"on": c.ID != ""}
	if c.ID == "" {
		return v
	}
	v["c"], v["guess"], v["voice"] = c, c.Next.guess(), a.voiceOK
	v["plane"] = traffic.PlaneName(c.Ask.Plane)
	if c.on() && c.Next.Made {
		v["speak"] = a.campSpoken(&c.Next)
	}
	return v
}

// campDo runs a page action (without the lock).
func (a *App) campDo(do, arg string) (map[string]any, error) {
	switch do {
	case "new":
		var q campAsk
		if json.Unmarshal([]byte(arg), &q) != nil {
			return nil, errors.New("Réglages illisibles.")
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.camp.on() {
			return nil, errors.New("Une campagne est déjà en cours.")
		}
		c, err := newCampaign(a.camp.path, q)
		if err != nil {
			return nil, err
		}
		a.camp = c
		c.save()
	case "stop":
		a.mu.Lock()
		defer a.mu.Unlock()
		a.camp = &Campaign{path: a.camp.path}
		a.camp.save()
	case "result":
		a.mu.Lock()
		defer a.mu.Unlock()
		return nil, a.camp.settle(arg)
	case "make":
		a.mu.Lock()
		if !a.camp.on() {
			a.mu.Unlock()
			return nil, errors.New("Aucune campagne en cours.")
		}
		q, id, n := a.camp.target(), a.camp.ID, a.camp.Next.N
		a.mu.Unlock()
		v, err := a.createMission(q)
		if err != nil {
			return nil, err
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if c := a.camp; c.ID == id && c.Next.N == n {
			m := &c.Next
			m.Made, m.Brief = true, v["brief"].(string)
			m.Path, _ = v["path"].(string)
			m.Seen, c.watch = campSeen{}, campWatch{}
			if q.Strike != nil {
				m.Lat, m.Lon = q.Strike.Lat, q.Strike.Lon
			}
			c.save()
		}
		return v, nil
	default:
		return nil, errors.New("Action inconnue.")
	}
	return nil, nil
}
