package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Controller screen: a person holds one or more positions, Ogma keeps the others.
// On a held position, Ogma no longer transmits: what it would have said becomes a
// suggestion, to say yourself on SRS or have Ogma say.

type proposal struct {
	id   int
	at   time.Time
	key  string // player: "own" or their seat
	x    *seat
	e    *atc.Engine
	p    *model.Pilot
	svc  string
	text string
}

type controlState struct {
	n     int
	asks  []*proposal
	delay int // seconds before Ogma speaks for you, 0: never
}

const askLife = 3 * time.Minute

var heldSvcs = []string{station.Ground, station.Tower, station.Approach, station.Civil, station.Military, station.Awacs, station.Jtac, station.Range}

func pilotSvc(p *model.Pilot) string {
	switch {
	case p.Svc != "":
		return p.Svc
	case p.Hail != "":
		return p.Hail
	}
	return station.Tower
}

// controls says whether at least one position is held here (lock held).
func (a *App) controls() bool { return a.e.Air != nil && len(a.e.Air.Held) > 0 }

// propose keeps the message if a person holds the position (lock held).
func (a *App) propose(x *seat, e *atc.Engine, p *model.Pilot, text string) bool {
	svc := pilotSvc(p)
	if !e.IsHeld(svc) {
		return false
	}
	c := &a.control
	c.n++
	key := "own"
	if x != nil && !x.host {
		key = traffic.PilotKey(x.peer.Name)
	}
	c.asks = append(c.asks, &proposal{c.n, time.Now(), key, x, e, p, svc, text})
	if len(c.asks) > 30 {
		c.asks = c.asks[1:]
	}
	return true
}

// utter has a message spoken by Ogma's voice, without going through the screen again.
func (a *App) utter(x *seat, p *model.Pilot, svc, text string) {
	if p.Svc != svc && p.Svc != "" { // they have changed frequency since
		q := *p
		q.Svc = svc
		p = &q
	}
	if x != nil && !x.host && a.sh != nil {
		a.sh.say(x, p, text)
		return
	}
	a.emit(p, text)
}

// controlTick forgets old suggestions and answers for the controller if they asked
// for it (lock held).
func (a *App) controlTick(now time.Time) {
	c := &a.control
	for _, k := range slices.Clone(c.asks) {
		switch age := now.Sub(k.at); {
		case c.delay > 0 && age > time.Duration(c.delay)*time.Second:
			c.drop(k.id)
			a.utter(k.x, k.p, k.svc, k.text)
		case age > askLife:
			c.drop(k.id)
		}
	}
}

func (c *controlState) drop(id int) {
	c.asks = slices.DeleteFunc(c.asks, func(k *proposal) bool { return k.id == id })
}

// controlSaid recognises the controller's voice on a position they hold: it is not
// a pilot message. The suggestion they have just spoken disappears (lock held).
func (a *App) controlSaid(text string, l []float64) bool {
	if !a.controls() {
		return false
	}
	on := ""
	for _, svc := range heldSvcs {
		q := &model.Pilot{Svc: svc}
		if own := a.e.Pilots["own"]; own != nil && station.EnRoute(svc) {
			c := *own
			c.Svc = svc
			q = &c
		}
		if a.e.IsHeld(svc) && slices.ContainsFunc(a.e.SvcFreqs(q), func(v float64) bool {
			return slices.ContainsFunc(l, func(x float64) bool { return x > v-0.012 && x < v+0.012 })
		}) {
			on = svc
			break
		}
	}
	if on == "" {
		return false
	}
	a.logLine("atc", text, "toi, contrôleur")
	said := strings.Fields(nlu.PlainText(text))
	best, id := 0.0, 0
	for _, k := range a.control.asks {
		if k.svc != on {
			continue
		}
		w := strings.Fields(nlu.PlainText(k.text))
		n := 0
		for _, x := range w {
			if slices.Contains(said, x) {
				n++
			}
		}
		if s := float64(n) / float64(max(len(w), 1)); s > best {
			best, id = s, k.id
		}
	}
	if best >= 0.4 {
		a.control.drop(id)
	}
	return true
}

// orders are the screen's ready-made phrases. %s: the runway.
var orders = []struct{ key, name, text, kind, phase string }{
	{"taxi", "Rouler", "taxi to holding point runway %s", "taxi", model.PhTaxi},
	{"lineup", "S'aligner", "runway %s, line up and wait", "lineup", model.PhLineup},
	{"takeoff", "Décoller", "runway %s, cleared for takeoff", "takeoff", model.PhTakeoff},
	{"continue", "Continuer", "runway %s, continue approach", "", ""},
	{"land", "Atterrir", "runway %s, cleared to land", "land", model.PhCleared},
	{"goaround", "Remettre les gaz", "go around", "goaround", model.PhPattern},
	{"hold", "Tenir position", "hold position", "", ""},
	{"standby", "Attendre", "standby", "", ""},
}

// controlCmd runs a screen command (lock held).
func (a *App) controlCmd(arg string) error {
	var c struct {
		Do, Svc, Key, Text, Order string
		On                        bool
		ID, Delay                 int
	}
	if err := json.Unmarshal([]byte(arg), &c); err != nil {
		return err
	}
	c.Text = strings.Join(strings.Fields(strings.ToValidUTF8(c.Text, "")), " ")
	if r := []rune(c.Text); len(r) > 300 {
		c.Text = string(r[:300])
	}
	s := &a.control
	switch c.Do {
	case "hold":
		if !slices.Contains(heldSvcs, c.Svc) || a.e.Air == nil {
			return fmt.Errorf("position inconnue")
		}
		k := desk.SeatKey(a.e.State, c.Svc)
		if a.e.Air.Held == nil {
			a.e.Air.Held = map[string]bool{}
		}
		if c.On {
			a.e.Air.Held[k] = true
			a.logLine("info", "Tu tiens la position "+a.e.Station(a.own(), c.Svc)+".", "")
			break
		}
		delete(a.e.Air.Held, k)
		s.asks = slices.DeleteFunc(s.asks, func(x *proposal) bool { return desk.SeatKey(x.e.State, x.svc) == k })
		a.logLine("info", "Ogma reprend la position "+a.e.Station(a.own(), c.Svc)+".", "")
	case "delay":
		s.delay = min(max(c.Delay, 0), 120)
	case "drop":
		s.drop(c.ID)
	case "say":
		i := slices.IndexFunc(s.asks, func(k *proposal) bool { return k.id == c.ID })
		if i < 0 {
			return fmt.Errorf("cette proposition a déjà été dite ou a expiré")
		}
		k := s.asks[i]
		s.drop(k.id)
		if c.Text != "" && c.Text != k.text {
			k.text, k.p.Last = c.Text, noCall(c.Text, k.p.Callsign)
		}
		a.utter(k.x, k.p, k.svc, k.text)
	case "free":
		x, e := a.controlSeat(c.Key)
		if e == nil {
			return fmt.Errorf("cet avion n'est plus en contact")
		}
		if !e.IsHeld(c.Svc) {
			return fmt.Errorf("prends d'abord cette position")
		}
		p := e.Pilots["own"]
		if station.IsSide(c.Svc) {
			p = e.SidePilot(c.Svc)
		}
		if p == nil {
			return fmt.Errorf("cet avion n'est plus en contact")
		}
		text, kind := c.Text, ""
		for _, o := range orders {
			if o.key == c.Order {
				rwy := p.Rwy
				if rwy == "" {
					arr, dep := e.Runways()
					if rwy = arr; e.Tr.Own != nil && e.Tr.Own.Ground {
						rwy = dep
					}
				}
				if text = o.text; strings.Contains(text, "%s") {
					text = fmt.Sprintf(text, rwy)
				}
				p.Last, p.LastRwy, kind = text, rwy, o.kind
				if o.phase != "" {
					p.Phase, p.Pending, p.ClearAt = o.phase, "", time.Time{}
				}
				text = e.InFrench(c.Svc, p.Callsign+", "+text+".", p.Callsign)
			}
		}
		if text == "" {
			return fmt.Errorf("écris un message")
		}
		if kind == "" && c.Order == "" {
			p.Last = noCall(text, p.Callsign)
			if !strings.Contains(strings.ToLower(text), strings.ToLower(p.Callsign)) {
				text = p.Callsign + ", " + text
			}
		}
		p.LastKind, p.LastAt = kind, e.Now()
		a.utter(x, p, c.Svc, text)
	default:
		return fmt.Errorf("commande inconnue")
	}
	return nil
}

func noCall(text, call string) string {
	if len(text) > len(call) && strings.EqualFold(text[:len(call)], call) {
		return strings.TrimLeft(text[len(call):], ", ")
	}
	return text
}

func (a *App) controlSeat(key string) (*seat, *atc.Engine) {
	if key == "own" {
		return nil, a.e
	}
	if a.sh != nil {
		if x := a.sh.seats[key]; x != nil && !x.host {
			return x, x.eng
		}
	}
	return nil, nil
}

var phaseNames = map[string]string{model.PhNew: "Contact", model.PhStart: "Mise en route", model.PhTaxi: "Roulage", model.PhHold: "Point d'attente", model.PhLineup: "Aligné", model.PhTakeoff: "Décollage", model.PhDep: "Départ", model.PhInbound: "Arrivée", model.PhPattern: "Tour de piste", model.PhCleared: "Autorisé à atterrir", model.PhRollout: "Roule sur la piste", model.PhLeft: "Parti", model.PhEnroute: "En route"}

// controlView is the state of the controller screen.
func (a *App) controlView() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	type strip struct {
		Key   string  `json:"key"`
		Call  string  `json:"call"`
		Name  string  `json:"name"`
		Type  string  `json:"type"`
		Svc   string  `json:"svc"`
		At    string  `json:"at"` // station in contact
		Phase string  `json:"phase"`
		Rwy   string  `json:"rwy"`
		Code  string  `json:"code"`
		Said  string  `json:"said"`
		Ago   int     `json:"ago"`
		Pos   *point  `json:"pos"`
		Dist  float64 `json:"dist"`
		Brg   int     `json:"brg"`
		Plan  string  `json:"plan"`
	}
	now := time.Now()
	strips := []strip{}
	own, flying := map[string]bool{}, map[*model.Filed]bool{}
	add := func(key, name string, e *atc.Engine) {
		p := e.Pilots["own"]
		if p == nil {
			return
		}
		s := strip{Key: key, Call: p.Callsign, Name: name, Phase: phaseNames[p.Phase], Rwy: p.Rwy, Code: p.Code, Ago: -1}
		at, svc, said := p.TalkAt, pilotSvc(p), p.Said
		for k, q := range e.Side {
			if q.TalkAt.After(at) {
				at, svc, said = q.TalkAt, k, q.Said
				if q.Svc != "" {
					svc = q.Svc
				}
			}
		}
		if at.IsZero() {
			return
		}
		s.Svc, s.At, s.Said, s.Ago = svc, e.Station(p, svc), said, int(e.Now().Sub(at).Seconds())
		if o := e.Tr.Own; o != nil {
			own[o.ID] = true
			lat, lon := e.F.Geo(o.Pos)
			v := a.e.F.Local(lat, lon)
			t := *o
			t.Pos = v
			q := toPoint(&t, p.Callsign)
			d := v.Sub(a.e.F.Center())
			s.Type, s.Pos, s.Dist, s.Brg = traffic.PlaneName(o.Type), &q, d.Len()/geo.Nm, int(d.Hdg())
		}
		if f := e.Plans.FiledPlan(); f != nil && f.Closed == "" {
			s.Plan = f.Plan.Line()
			flying[f] = true
		}
		strips = append(strips, s)
	}
	add("own", a.player, a.e)
	if a.sh != nil {
		for k, x := range a.sh.seats {
			if !x.host {
				add(k, x.peer.Name, x.eng)
			}
		}
	}
	sort.SliceStable(strips, func(i, j int) bool { return strips[i].Ago < strips[j].Ago })
	asks := []map[string]any{}
	for _, k := range a.control.asks {
		asks = append(asks, map[string]any{"id": k.id, "key": k.key, "call": k.p.Callsign, "svc": k.svc, "at": k.e.Station(k.p, k.svc), "text": k.text, "age": int(now.Sub(k.at).Seconds())})
	}
	pos := []map[string]any{}
	for _, svc := range heldSvcs {
		q := &model.Pilot{Svc: svc, Rule: a.own().Rule}
		if len(a.e.SvcFreqs(q)) == 0 {
			continue // no en-route control on the historical maps
		}
		pos = append(pos, map[string]any{"svc": svc, "name": a.e.Station(q, svc), "freq": desk.SvcFreq(a.e.State, q), "held": a.e.IsHeld(svc)})
	}
	tr := []point{}
	for _, t := range a.e.Tr.List() {
		if !own[t.ID] {
			tr = append(tr, toPoint(t, traffic.PlaneName(t.Type)))
		}
	}
	l := []entry{}
	for i := len(a.log) - 1; i >= 0 && len(l) < 40; i-- {
		if x := a.log[i]; x.Who == "atc" || x.Who == "moi" || x.Who == "joueur" {
			l = append(l, x)
		}
	}
	os := []map[string]string{}
	for _, o := range orders {
		os = append(os, map[string]string{"key": o.key, "name": o.name})
	}
	plans := []map[string]string{}
	for _, f := range append([]*model.Filed{a.plans.Mine}, a.plans.Got...) {
		if f != nil && !flying[f] && f.Closed == "" && f.Plan.Map == a.e.F.Map {
			plans = append(plans, map[string]string{"call": f.Plan.Call, "line": f.Plan.Line()})
		}
	}
	mode := "solo"
	link := ""
	if a.sh != nil {
		mode = "partage"
		if v, ok := a.sh.linkView()["text"].(string); ok {
			link = v
		}
	}
	tab := a.phoneURL()
	if tab != "" {
		tab += "controle"
	}
	arr, dep := a.e.Runways()
	return map[string]any{"tab": tab, "positions": pos, "strips": strips, "asks": asks, "plans": plans, "traffic": tr, "log": l, "orders": os, "delay": a.control.delay, "mode": mode, "link": link, "standby": a.standby(),
		"arr": arr, "dep": dep, "wind": model.Trim(a.e.WindText()), "qnh": model.Trim(a.e.QnhText()), "field": fieldView(a.e, a.e.F, a.own()), "voice": a.syn != nil}
}
