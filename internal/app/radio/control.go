package radio

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/app/party"
	"ogma/internal/config"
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

var HeldSvcs = []string{station.Ground, station.Tower, station.Approach, station.Civil, station.Military, station.Info, station.Awacs, station.Jtac, station.Range}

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
	k := &proposal{Id: c.n, at: time.Now(), Key: key, x: x, e: e, p: p, Svc: svc, Text: text, by: p.LastBy, seat: desk.SeatKey(e.State, svc), strip: e.F,
		rwy: p.LastRwy != "" || geo.ReRunways.MatchString(p.Last)}
	if station.EnRoute(svc) {
		k.zone = e.Zone(p)
	}
	c.Asks = append(c.Asks, k)
	if len(c.Asks) > 30 {
		c.Asks = c.Asks[1:]
	}
	return true
}

// Forget drops every suggestion: their pilots are no longer followed (lock held).
func (a *Control) Forget() { a.Desk.Asks = nil }

// utter has a message spoken by Ogma's voice, without going through the screen again.
func (a *Control) utter(x *multi.Seat, p *model.Pilot, text string) {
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
	c.forget()
	for _, k := range slices.Clone(c.Asks) {
		switch age := now.Sub(k.at); {
		case c.delay > 0 && age > time.Duration(c.delay)*time.Second:
			c.drop(k.Id)
			a.utter(k.x, k.pilot(), k.Text)
		case age > config.Radio.AskLife:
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
		if a.E.IsHeld(svc) && station.OnAny(l, a.E.SvcFreqs(q)) {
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

type order struct{ Key, name, Text, kind, phase string }

// Orders are the screen's ready-made phrases. %s: the runway.
var Orders = []order{
	{"taxi", "Rouler", "taxi to holding point runway %s", "taxi", model.PhTaxi},
	{"lineup", "S'aligner", "runway %s, line up and wait", "lineup", model.PhLineup},
	{"takeoff", "Décoller", "runway %s, cleared for takeoff", "takeoff", model.PhTakeoff},
	{"continue", "Continuer", "runway %s, continue approach", "", ""},
	{"land", "Atterrir", "runway %s, cleared to land", "land", model.PhCleared},
	{"goaround", "Remettre les gaz", "go around", "goaround", model.PhPattern},
	{"hold", "Tenir position", "hold position", "", ""},
	{"standby", "Attendre", "standby", "", ""},
}

// controlAsk is a command of the screen.
type controlAsk struct {
	Do, Svc, Key, Text, Order string
	On                        bool
	ID, Delay                 int
}

// ControlCmd runs a screen command (lock held).
func (a *Control) ControlCmd(arg string) error {
	var c controlAsk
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
		return a.holdPosition(c.Svc, c.On)
	case "delay":
		s.delay = min(max(c.Delay, 0), 120)
	case "drop":
		s.drop(c.ID)
	case "say":
		return a.sayProposal(c.ID, c.Text)
	case "free":
		return a.sayMessage(c)
	default:
		return fmt.Errorf("commande inconnue")
	}
	return nil
}

// holdPosition gives a position to the person at the screen, or back to Ogma (lock held).
func (a *Control) holdPosition(svc string, on bool) error {
	if !slices.Contains(HeldSvcs, svc) || a.E.Air == nil {
		return fmt.Errorf("position inconnue")
	}
	k := desk.SeatKey(a.E.State, svc)
	if a.E.Air.Held == nil {
		a.E.Air.Held = map[string]bool{}
	}
	if on {
		a.E.Air.Held[k] = true
		a.LogLine("info", "Tu tiens la position "+a.E.Station(a.Own(), svc)+".", "")
		return nil
	}
	delete(a.E.Air.Held, k)
	a.Desk.Asks = slices.DeleteFunc(a.Desk.Asks, func(x *proposal) bool { return x.seat == k })
	a.LogLine("info", "Ogma reprend la position "+a.E.Station(a.Own(), svc)+".", "")
	return nil
}

// sayProposal has Ogma say a suggestion, with another text if one is given (lock held).
func (a *Control) sayProposal(id int, text string) error {
	s := &a.Desk
	s.forget()
	i := slices.IndexFunc(s.Asks, func(k *proposal) bool { return k.Id == id })
	if i < 0 {
		return fmt.Errorf("cette proposition a déjà été dite ou a expiré")
	}
	k := s.Asks[i]
	s.drop(k.Id)
	if text != "" && text != k.Text {
		if k.Text = text; k.hears() { // whatever was suggested since, this is what the pilot hears last
			k.p.Last, k.p.LastBy = noCall(text, k.p.Callsign), k.by
		}
	}
	a.utter(k.x, k.pilot(), k.Text)
	return nil
}

// sayMessage has Ogma say an order or a free text to an aircraft (lock held).
func (a *Control) sayMessage(c controlAsk) error {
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
			text, kind = giveOrder(e, p, o, c.Svc), o.kind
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
	p.Telling(e.Sender(p, c.Svc))
	if p.Svc != c.Svc && p.Svc != "" { // said from a position they are not talking to
		q := *p
		q.Svc = c.Svc
		p = &q
	}
	a.utter(x, p, text)
	return nil
}

// giveOrder changes the pilot's situation as the order says, and returns the message.
func giveOrder(e *atc.Engine, p *model.Pilot, o order, svc string) string {
	rwy := p.Rwy
	if rwy == "" {
		arr, dep := e.Runways()
		if rwy = arr; e.Tr.Own != nil && e.Tr.Own.Ground {
			rwy = dep
		}
	}
	text := o.Text
	if strings.Contains(text, "%s") {
		text = fmt.Sprintf(text, rwy)
	}
	p.Last, p.LastRwy = text, rwy
	if o.phase != "" {
		p.Phase, p.Pending, p.ClearAt = o.phase, "", time.Time{}
	}
	return e.InFrench(svc, p.Callsign+", "+text+".", p.Callsign)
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
