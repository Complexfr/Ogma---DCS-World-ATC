package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Écran de contrôleur : une personne tient une ou plusieurs positions, Ogma
// garde les autres. Sur une position tenue, Ogma n'émet plus : ce qu'il aurait
// dit devient une proposition, à dire soi-même sur SRS ou à faire dire.

//go:embed assets/control.html
var controlHTML []byte

type proposal struct {
	id   int
	at   time.Time
	key  string // joueur : "own" ou sa place
	x    *seat
	e    *Engine
	p    *Pilot
	svc  string
	text string
}

type controlState struct {
	n     int
	asks  []*proposal
	delay int // secondes avant qu'Ogma parle à ta place, 0 : jamais
}

const askLife = 3 * time.Minute

var heldSvcs = []string{svcGround, svcTower, svcApproach, svcCivil, svcMilitary, svcAwacs, svcJtac, svcRange}

func pilotSvc(p *Pilot) string {
	switch {
	case p.Svc != "":
		return p.Svc
	case p.hail != "":
		return p.hail
	}
	return svcTower
}

// controls dit si une position au moins est tenue ici (verrou tenu).
func (a *App) controls() bool { return a.e.Air != nil && len(a.e.Air.held) > 0 }

func (e *Engine) isHeld(svc string) bool { return e.Air != nil && e.Air.held[seatKey(e, svc)] }

// propose garde le message si une personne tient la position (verrou tenu).
func (a *App) propose(x *seat, e *Engine, p *Pilot, text string) bool {
	svc := pilotSvc(p)
	if !e.isHeld(svc) {
		return false
	}
	c := &a.control
	c.n++
	key := "own"
	if x != nil && !x.host {
		key = pilotKey(x.peer.Name)
	}
	c.asks = append(c.asks, &proposal{c.n, time.Now(), key, x, e, p, svc, text})
	if len(c.asks) > 30 {
		c.asks = c.asks[1:]
	}
	return true
}

// utter fait dire un message par la voix d'Ogma, sans repasser par l'écran.
func (a *App) utter(x *seat, p *Pilot, svc, text string) {
	if p.Svc != svc && p.Svc != "" { // il a changé de fréquence depuis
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

// controlTick oublie les propositions anciennes et répond à la place du
// contrôleur s'il l'a demandé (verrou tenu).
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

// controlSaid reconnaît la voix du contrôleur sur une position qu'il tient :
// elle n'est pas un message de pilote. La proposition qu'il vient de dire
// disparaît (verrou tenu).
func (a *App) controlSaid(text string, l []float64) bool {
	if !a.controls() {
		return false
	}
	on := ""
	for _, svc := range heldSvcs {
		q := &Pilot{Svc: svc}
		if own := a.e.Pilots["own"]; own != nil && routeSvc(svc) {
			c := *own
			c.Svc = svc
			q = &c
		}
		if a.e.isHeld(svc) && slices.ContainsFunc(a.e.svcFreqs(q), func(v float64) bool {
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
	said := strings.Fields(plainText(text))
	best, id := 0.0, 0
	for _, k := range a.control.asks {
		if k.svc != on {
			continue
		}
		w := strings.Fields(plainText(k.text))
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

// orders sont les phrases toutes prêtes de l'écran. %s : la piste.
var orders = []struct{ key, name, text, kind, phase string }{
	{"taxi", "Rouler", "taxi to holding point runway %s", "taxi", phTaxi},
	{"lineup", "S'aligner", "runway %s, line up and wait", "lineup", phLineup},
	{"takeoff", "Décoller", "runway %s, cleared for takeoff", "takeoff", phTakeoff},
	{"continue", "Continuer", "runway %s, continue approach", "", ""},
	{"land", "Atterrir", "runway %s, cleared to land", "land", phCleared},
	{"goaround", "Remettre les gaz", "go around", "goaround", phPattern},
	{"hold", "Tenir position", "hold position", "", ""},
	{"standby", "Attendre", "standby", "", ""},
}

// controlCmd exécute une commande de l'écran (verrou tenu).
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
		k := seatKey(a.e, c.Svc)
		if a.e.Air.held == nil {
			a.e.Air.held = map[string]bool{}
		}
		if c.On {
			a.e.Air.held[k] = true
			a.logLine("info", "Tu tiens la position "+a.e.station(a.own(), c.Svc)+".", "")
			break
		}
		delete(a.e.Air.held, k)
		s.asks = slices.DeleteFunc(s.asks, func(x *proposal) bool { return seatKey(x.e, x.svc) == k })
		a.logLine("info", "Ogma reprend la position "+a.e.station(a.own(), c.Svc)+".", "")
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
			k.text, k.p.last = c.Text, noCall(c.Text, k.p.Callsign)
		}
		a.utter(k.x, k.p, k.svc, k.text)
	case "free":
		x, e := a.controlSeat(c.Key)
		if e == nil {
			return fmt.Errorf("cet avion n'est plus en contact")
		}
		if !e.isHeld(c.Svc) {
			return fmt.Errorf("prends d'abord cette position")
		}
		p := e.Pilots["own"]
		if sideSvc(c.Svc) {
			p = e.sidePilot(c.Svc)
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
				p.last, p.lastRwy, kind = text, rwy, o.kind
				if o.phase != "" {
					p.Phase, p.Pending, p.clearAt = o.phase, "", time.Time{}
				}
				text = e.french(c.Svc, p.Callsign+", "+text+".", p.Callsign)
			}
		}
		if text == "" {
			return fmt.Errorf("écris un message")
		}
		if kind == "" && c.Order == "" {
			p.last = noCall(text, p.Callsign)
			if !strings.Contains(strings.ToLower(text), strings.ToLower(p.Callsign)) {
				text = p.Callsign + ", " + text
			}
		}
		p.lastKind, p.lastAt = kind, e.Now()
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

func (a *App) controlSeat(key string) (*seat, *Engine) {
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

var phaseNames = map[string]string{phNew: "Contact", phStart: "Mise en route", phTaxi: "Roulage", phHold: "Point d'attente", phLineup: "Aligné", phTakeoff: "Décollage", phDep: "Départ", phInbound: "Arrivée", phPattern: "Tour de piste", phCleared: "Autorisé à atterrir", phRollout: "Roule sur la piste", phLeft: "Parti", phEnroute: "En route"}

// controlView est l'état de l'écran de contrôleur.
func (a *App) controlView() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	type strip struct {
		Key   string  `json:"key"`
		Call  string  `json:"call"`
		Name  string  `json:"name"`
		Type  string  `json:"type"`
		Svc   string  `json:"svc"`
		At    string  `json:"at"` // station en contact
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
	own, flying := map[string]bool{}, map[*filed]bool{}
	add := func(key, name string, e *Engine) {
		p := e.Pilots["own"]
		if p == nil {
			return
		}
		s := strip{Key: key, Call: p.Callsign, Name: name, Phase: phaseNames[p.Phase], Rwy: p.Rwy, Code: p.Code, Ago: -1}
		at, svc, said := p.talkAt, pilotSvc(p), p.said
		for k, q := range e.Side {
			if q.talkAt.After(at) {
				at, svc, said = q.talkAt, k, q.said
				if q.Svc != "" {
					svc = q.Svc
				}
			}
		}
		if at.IsZero() {
			return
		}
		s.Svc, s.At, s.Said, s.Ago = svc, e.station(p, svc), said, int(e.Now().Sub(at).Seconds())
		if o := e.Tr.Own; o != nil {
			own[o.ID] = true
			lat, lon := e.F.Geo(o.Pos)
			v := a.e.F.Local(lat, lon)
			t := *o
			t.Pos = v
			q := toPoint(&t, p.Callsign)
			d := v.Sub(a.e.F.Center())
			s.Type, s.Pos, s.Dist, s.Brg = planeName(o.Type), &q, d.Len()/nm, int(d.Hdg())
		}
		if f := e.filedPlan(); f != nil && f.Closed == "" {
			s.Plan = f.Plan.line()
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
		asks = append(asks, map[string]any{"id": k.id, "key": k.key, "call": k.p.Callsign, "svc": k.svc, "at": k.e.station(k.p, k.svc), "text": k.text, "age": int(now.Sub(k.at).Seconds())})
	}
	pos := []map[string]any{}
	for _, svc := range heldSvcs {
		q := &Pilot{Svc: svc, Rule: a.own().Rule}
		if len(a.e.svcFreqs(q)) == 0 {
			continue // pas de contrôle en route sur les théâtres d'époque
		}
		pos = append(pos, map[string]any{"svc": svc, "name": a.e.station(q, svc), "freq": svcFreq(a.e, q), "held": a.e.isHeld(svc)})
	}
	tr := []point{}
	for _, t := range a.e.Tr.List() {
		if !own[t.ID] {
			tr = append(tr, toPoint(t, planeName(t.Type)))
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
	for _, f := range append([]*filed{a.plans.Mine}, a.plans.Got...) {
		if f != nil && !flying[f] && f.Closed == "" && f.Plan.Map == a.e.F.Map {
			plans = append(plans, map[string]string{"call": f.Plan.Call, "line": f.Plan.line()})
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
		"arr": arr, "dep": dep, "wind": trim(a.e.windText()), "qnh": trim(a.e.qnhText()), "field": fieldView(a.e, a.e.F, a.own()), "voice": a.syn != nil}
}
