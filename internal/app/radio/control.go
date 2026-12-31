package radio

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/app/party"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Control gives the positions held by a person their screen.
type Control struct {
	*core.Base
	Plans   *party.Plans
	Sharing *multi.Sharing
	Radio   *Radio

	Desk controlState
}

// Controller screen: a person holds one or more positions, Ogma keeps the others.
// On a held position, Ogma no longer transmits: what it would have said becomes a
// suggestion, to say yourself on SRS or have Ogma say.

type proposal struct {
	Id   int
	at   time.Time
	Key  string // player: "own" or their seat
	x    *multi.Seat
	e    *atc.Engine
	p    *model.Pilot
	Svc  string
	Text string
}

const askLife = 3 * time.Minute

var HeldSvcs = []string{station.Ground, station.Tower, station.Approach, station.Civil, station.Military, station.Awacs, station.Jtac, station.Range}

func pilotSvc(p *model.Pilot) string {
	switch {
	case p.Svc != "":
		return p.Svc
	case p.Hail != "":
		return p.Hail
	}
	return station.Tower
}

// Controls says whether at least one position is held here (lock held).
func (a *Control) Controls() bool { return a.E.Air != nil && len(a.E.Air.Held) > 0 }

// Propose keeps the message if a person holds the position (lock held).
func (a *Control) Propose(x *multi.Seat, e *atc.Engine, p *model.Pilot, text string) bool {
	svc := pilotSvc(p)
	if !e.IsHeld(svc) {
		return false
	}
	c := &a.Desk
	c.n++
	key := "own"
	if x != nil && !x.Host {
		key = traffic.PilotKey(x.Peer.Name)
	}
	c.Asks = append(c.Asks, &proposal{c.n, time.Now(), key, x, e, p, svc, text})
	if len(c.Asks) > 30 {
		c.Asks = c.Asks[1:]
	}
	return true
}

// utter has a message spoken by Ogma's voice, without going through the screen again.
func (a *Control) utter(x *multi.Seat, p *model.Pilot, svc, text string) {
	if p.Svc != svc && p.Svc != "" { // they have changed frequency since
		q := *p
		q.Svc = svc
		p = &q
	}
	if x != nil && !x.Host && a.Sharing.Sh != nil {
		a.Sharing.Sh.Say(x, p, text)
		return
	}
	a.Radio.Emit(p, text)
}

// ControlTick forgets old suggestions and answers for the controller if they asked
// for it (lock held).
func (a *Control) ControlTick(now time.Time) {
	c := &a.Desk
	for _, k := range slices.Clone(c.Asks) {
		switch age := now.Sub(k.at); {
		case c.delay > 0 && age > time.Duration(c.delay)*time.Second:
			c.drop(k.Id)
			a.utter(k.x, k.p, k.Svc, k.Text)
		case age > askLife:
			c.drop(k.Id)
		}
	}
}

// ControlSaid recognises the controller's voice on a position they hold: it is not
// a pilot message. The suggestion they have just spoken disappears (lock held).
func (a *Control) ControlSaid(text string, l []float64) bool {
	if !a.Controls() {
		return false
	}
	on := ""
	for _, svc := range HeldSvcs {
		q := &model.Pilot{Svc: svc}
		if own := a.E.Pilots["own"]; own != nil && station.EnRoute(svc) {
			c := *own
			c.Svc = svc
			q = &c
		}
		if a.E.IsHeld(svc) && slices.ContainsFunc(a.E.SvcFreqs(q), func(v float64) bool {
			return slices.ContainsFunc(l, func(x float64) bool { return x > v-0.012 && x < v+0.012 })
		}) {
			on = svc
			break
		}
	}
	if on == "" {
		return false
	}
	a.LogLine("atc", text, "toi, contrôleur")
	said := strings.Fields(nlu.PlainText(text))
	best, id := 0.0, 0
	for _, k := range a.Desk.Asks {
		if k.Svc != on {
			continue
		}
		w := strings.Fields(nlu.PlainText(k.Text))
		n := 0
		for _, x := range w {
			if slices.Contains(said, x) {
				n++
			}
		}
		if s := float64(n) / float64(max(len(w), 1)); s > best {
			best, id = s, k.Id
		}
	}
	if best >= 0.4 {
		a.Desk.drop(id)
	}
	return true
}

// Orders are the screen's ready-made phrases. %s: the runway.
var Orders = []struct{ Key, name, Text, kind, phase string }{
	{"taxi", "Rouler", "taxi to holding point runway %s", "taxi", model.PhTaxi},
	{"lineup", "S'aligner", "runway %s, line up and wait", "lineup", model.PhLineup},
	{"takeoff", "Décoller", "runway %s, cleared for takeoff", "takeoff", model.PhTakeoff},
	{"continue", "Continuer", "runway %s, continue approach", "", ""},
	{"land", "Atterrir", "runway %s, cleared to land", "land", model.PhCleared},
	{"goaround", "Remettre les gaz", "go around", "goaround", model.PhPattern},
	{"hold", "Tenir position", "hold position", "", ""},
	{"standby", "Attendre", "standby", "", ""},
}

// ControlCmd runs a screen command (lock held).
func (a *Control) ControlCmd(arg string) error {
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
	s := &a.Desk
	switch c.Do {
	case "hold":
		if !slices.Contains(HeldSvcs, c.Svc) || a.E.Air == nil {
			return fmt.Errorf("position inconnue")
		}
		k := desk.SeatKey(a.E.State, c.Svc)
		if a.E.Air.Held == nil {
			a.E.Air.Held = map[string]bool{}
		}
		if c.On {
			a.E.Air.Held[k] = true
			a.LogLine("info", "Tu tiens la position "+a.E.Station(a.Own(), c.Svc)+".", "")
			break
		}
		delete(a.E.Air.Held, k)
		s.Asks = slices.DeleteFunc(s.Asks, func(x *proposal) bool { return desk.SeatKey(x.e.State, x.Svc) == k })
		a.LogLine("info", "Ogma reprend la position "+a.E.Station(a.Own(), c.Svc)+".", "")
	case "delay":
		s.delay = min(max(c.Delay, 0), 120)
	case "drop":
		s.drop(c.ID)
	case "say":
		i := slices.IndexFunc(s.Asks, func(k *proposal) bool { return k.Id == c.ID })
		if i < 0 {
			return fmt.Errorf("cette proposition a déjà été dite ou a expiré")
		}
		k := s.Asks[i]
		s.drop(k.Id)
		if c.Text != "" && c.Text != k.Text {
			k.Text, k.p.Last = c.Text, noCall(c.Text, k.p.Callsign)
		}
		a.utter(k.x, k.p, k.Svc, k.Text)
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
		for _, o := range Orders {
			if o.Key == c.Order {
				rwy := p.Rwy
				if rwy == "" {
					arr, dep := e.Runways()
					if rwy = arr; e.Tr.Own != nil && e.Tr.Own.Ground {
						rwy = dep
					}
				}
				if text = o.Text; strings.Contains(text, "%s") {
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

func (a *Control) controlSeat(key string) (*multi.Seat, *atc.Engine) {
	if key == "own" {
		return nil, a.E
	}
	if a.Sharing.Sh != nil {
		if x := a.Sharing.Sh.Seats[key]; x != nil && !x.Host {
			return x, x.Eng
		}
	}
	return nil, nil
}

var phaseNames = map[string]string{model.PhNew: "Contact", model.PhStart: "Mise en route", model.PhTaxi: "Roulage", model.PhHold: "Point d'attente", model.PhLineup: "Aligné", model.PhTakeoff: "Décollage", model.PhDep: "Départ", model.PhInbound: "Arrivée", model.PhPattern: "Tour de piste", model.PhCleared: "Autorisé à atterrir", model.PhRollout: "Roule sur la piste", model.PhLeft: "Parti", model.PhEnroute: "En route"}

// ControlView is the state of the controller screen; tab is the address for a phone.
func (a *Control) ControlView(tab string) map[string]any {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	type strip struct {
		Key   string      `json:"key"`
		Call  string      `json:"call"`
		Name  string      `json:"name"`
		Type  string      `json:"type"`
		Svc   string      `json:"svc"`
		At    string      `json:"at"` // station in contact
		Phase string      `json:"phase"`
		Rwy   string      `json:"rwy"`
		Code  string      `json:"code"`
		Said  string      `json:"said"`
		Ago   int         `json:"ago"`
		Pos   *core.Point `json:"pos"`
		Dist  float64     `json:"dist"`
		Brg   int         `json:"brg"`
		Plan  string      `json:"plan"`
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
			v := a.E.F.Local(lat, lon)
			t := *o
			t.Pos = v
			q := core.ToPoint(&t, p.Callsign)
			d := v.Sub(a.E.F.Center())
			s.Type, s.Pos, s.Dist, s.Brg = traffic.PlaneName(o.Type), &q, d.Len()/geo.Nm, int(d.Hdg())
		}
		if f := e.Plans.FiledPlan(); f != nil && f.Closed == "" {
			s.Plan = f.Plan.Line()
			flying[f] = true
		}
		strips = append(strips, s)
	}
	add("own", a.Player, a.E)
	if a.Sharing.Sh != nil {
		for k, x := range a.Sharing.Sh.Seats {
			if !x.Host {
				add(k, x.Peer.Name, x.Eng)
			}
		}
	}
	sort.SliceStable(strips, func(i, j int) bool { return strips[i].Ago < strips[j].Ago })
	asks := []map[string]any{}
	for _, k := range a.Desk.Asks {
		asks = append(asks, map[string]any{"id": k.Id, "key": k.Key, "call": k.p.Callsign, "svc": k.Svc, "at": k.e.Station(k.p, k.Svc), "text": k.Text, "age": int(now.Sub(k.at).Seconds())})
	}
	pos := []map[string]any{}
	for _, svc := range HeldSvcs {
		q := &model.Pilot{Svc: svc, Rule: a.Own().Rule}
		if len(a.E.SvcFreqs(q)) == 0 {
			continue // no en-route control on the historical maps
		}
		pos = append(pos, map[string]any{"svc": svc, "name": a.E.Station(q, svc), "freq": desk.SvcFreq(a.E.State, q), "held": a.E.IsHeld(svc)})
	}
	tr := []core.Point{}
	for _, t := range a.E.Tr.List() {
		if !own[t.ID] {
			tr = append(tr, core.ToPoint(t, traffic.PlaneName(t.Type)))
		}
	}
	l := []core.Entry{}
	for i := len(a.Log) - 1; i >= 0 && len(l) < 40; i-- {
		if x := a.Log[i]; x.Who == "atc" || x.Who == "moi" || x.Who == "joueur" {
			l = append(l, x)
		}
	}
	os := []map[string]string{}
	for _, o := range Orders {
		os = append(os, map[string]string{"key": o.Key, "name": o.name})
	}
	plans := []map[string]string{}
	for _, f := range append([]*model.Filed{a.Plans.Book.Mine}, a.Plans.Book.Got...) {
		if f != nil && !flying[f] && f.Closed == "" && f.Plan.Map == a.E.F.Map {
			plans = append(plans, map[string]string{"call": f.Plan.Call, "line": f.Plan.Line()})
		}
	}
	mode := "solo"
	link := ""
	if a.Sharing.Sh != nil {
		mode = "partage"
		if v, ok := a.Sharing.Sh.LinkView()["text"].(string); ok {
			link = v
		}
	}
	if tab != "" {
		tab += "controle"
	}
	arr, dep := a.E.Runways()
	return map[string]any{"tab": tab, "positions": pos, "strips": strips, "asks": asks, "plans": plans, "traffic": tr, "log": l, "orders": os, "delay": a.Desk.delay, "mode": mode, "link": link, "standby": a.Standby(),
		"arr": arr, "dep": dep, "wind": model.Trim(a.E.WindText()), "qnh": model.Trim(a.E.QnhText()), "field": core.FieldView(a.E, a.E.F, a.Own()), "voice": a.Syn != nil}
}
