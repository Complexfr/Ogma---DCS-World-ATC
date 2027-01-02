package atc

import (
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

// Addressed tells which station without an airfield a message is for, when
// frequencies do not count.
func (e *Engine) Addressed(text string) string {
	if geo.SideFreqs[e.F.Map] == nil {
		return ""
	}
	t := nlu.PlainText(text)
	if e.Said != "" {
		if x := french.FromFrenchSide(station.Awacs, e.Said); x != "" {
			t = x
		}
	}
	w := strings.Fields(t)
	head := strings.Join(w[:min(len(w), 7)], " ")
	switch {
	case nlu.ReBoatApp.MatchString(head):
		return station.BoatApp
	case nlu.ReGuard.MatchString(t):
		return station.Guard
	case nlu.ReBoat.MatchString(head):
		return station.Boat
	case tactical.ReJtac.MatchString(head):
		return station.Jtac
	case tactical.ReRange.MatchString(head):
		return station.Range
	case nlu.ReMarshal.MatchString(head):
		return station.Marshal
	case nlu.ReMagic.MatchString(head), e.Awacs != "" && strings.Contains(head+" ", strings.ToLower(e.Awacs)+" "):
		return station.Awacs
	}
	q := nlu.Parsed{}
	nlu.Normalize(text, e.names(), e.F, &q)
	if q.Station != nil || q.Svc != "" {
		return ""
	}
	if in := nlu.PickOrder(nlu.AwacsOrders, t, 0); in == "dope" || in == "picture" || in == "declare" {
		return station.Awacs
	}
	if e.Said != "" && e.SideLast != "" {
		if x := french.FromFrenchSide(e.SideLast, e.Said); x != "" {
			t = x
		}
	}
	if e.SideLast != "" && e.Now().Sub(e.SideAt) < config.Talk.SideLife && nlu.PickOrder(nlu.OrdersOf(e.SideLast), t, 0) != "" {
		return e.SideLast
	}
	return ""
}

func (e *Engine) names() string {
	if p := e.Pilots["own"]; p != nil {
		return p.Accepted()
	}
	return ""
}

// sideCall is a message to a station without an airfield.
type sideCall struct {
	p     *model.Pilot
	q     nlu.Parsed
	svc   string
	text  string // in English
	raw   string // as the pilot said it
	plain string // text in lower case, without punctuation
	order string // what the pilot wants, "" if not understood
	first bool   // first call, without naming the station
}

// HearSide handles a message to a station without an airfield: AWACS, carrier, range...
// Returns an explanation if nobody could hear it.
func (e *Engine) HearSide(svc, text string) string {
	if !station.OwnStation(svc) && e.Ship() == nil {
		return "aucun porte-avions visible dans cette mission"
	}
	raw := text
	if e.Said != "" {
		raw = e.Said
		if x := french.FromFrenchSide(svc, e.Said); x != "" {
			text = x
		}
		e.Said = ""
	}
	if !e.InReach(svc) {
		return desk.TooFar
	}
	c := e.openSide(svc, text, raw)
	p := c.p
	if svc != station.Guard && e.PresetTalk(p, c.q.Norm, text, raw) {
		return ""
	}
	if e.sideOrder(c) {
		defer e.Understood(p, c.order)
	}
	e.WeakNote(p, svc)
	defer func() { p.Pre = "" }()
	if done, why := e.Codes.AuthHear(p, svc, raw, c.order, func() { e.HearSide(svc, text) }); done {
		return why
	}
	if e.sideInfo(c) {
		return ""
	}
	e.gradeSide(c)
	if c.order == "" {
		e.sideUnclear(c)
		return ""
	}
	p.Misses = 0
	e.MarkDid(c.order)
	e.sideAnswer(c)
	return ""
}

// openSide notes who is calling the station.
func (e *Engine) openSide(svc, text, raw string) *sideCall {
	p := e.SidePilot(svc)
	if p.Svc != svc {
		p.Svc, p.Greeted = svc, false
	}
	c := &sideCall{p: p, svc: svc, text: text, raw: raw, plain: nlu.PlainText(text)}
	c.q.Norm = nlu.Normalize(text, p.Accepted(), e.F, &c.q)
	if c.q.Callsign != "" {
		p.Callsign = c.q.Callsign
	}
	e.Objected(p, map[bool]string{true: "negative"}[strings.HasPrefix(c.q.Norm, "negative") || strings.HasPrefix(c.q.Norm, "disregard")])
	c.first = !p.Greeted && !(svc == station.Awacs && e.Awacs != "" && strings.Contains(c.plain, strings.ToLower(e.Awacs)))
	p.Contacted, e.SideLast, e.SideAt = true, svc, e.Now()
	return c
}

// sideOrder finds what the pilot wants, if need be among the phrases learned. True for
// a request understood without them.
func (e *Engine) sideOrder(c *sideCall) bool {
	c.order = nlu.PickOrder(nlu.OrdersOf(c.svc), c.plain, 0.3)
	if c.order == "" {
		if x, sure := nlu.Learned.Find(c.svc, c.q.Norm); sure {
			c.order, c.p.Taught = x, nlu.Taught{Norm: c.q.Norm, In: x, At: e.Now()}
		}
		return false
	}
	return c.order != "ack" && c.order != "ball"
}

// sideInfo gives what every station gives: QNH, wind, runway, frequency. False if the
// pilot asks for something else.
func (e *Engine) sideInfo(c *sideCall) bool {
	p := c.p
	r := nlu.Parse(c.text, p.Accepted(), nil, e.F)
	if c.order != "" && !(station.OwnStation(c.svc) && nlu.ReInfoAsk.MatchString(r.Norm)) {
		return false
	}
	if c.svc == station.Guard || !nlu.InfoAsk[r.Intent] || r.Score < config.Hearing.Sure || !r.Request && len(strings.Fields(r.Norm)) >= 12 {
		return false
	}
	if e.Now().Sub(p.LastAt) < config.Talk.Answer && reDigits.MatchString(r.Norm) {
		return false // readback of the numbers
	}
	p.Misses = 0
	e.act(p, r)
	return true
}

// gradeSide has the message graded, unless it is a mere acknowledgement.
func (e *Engine) gradeSide(c *sideCall) {
	p := c.p
	if c.q.Score = 1; c.order == "" && !(e.Now().Sub(p.LastAt) < config.Talk.Silent && p.Last != "") {
		c.q.Score = 0
	}
	p.TalkAt, p.Said, p.Replied = e.Now(), c.raw, true
	if c.order != "ball" && c.order != "ack" {
		e.Grade(p, p.Grade(c.text, c.q, "", c.first))
	}
}

// sideUnclear asks to repeat a message that was not understood.
func (e *Engine) sideUnclear(c *sideCall) {
	p := c.p
	p.Misses++
	e.Miss(p, c.text, c.q.Norm)
	e.NotGot(p, c.q.Norm)
	if e.Now().Sub(p.LastAt) < config.Talk.Silent && p.Last != "" && p.Misses < 2 {
		return // readback
	}
	switch c.svc {
	case station.Guard: // shared frequency: answer only a recognised distress call
	case station.Jtac:
		e.Say(p, "", "", "say again, ready for 9 line, in hot or off")
	case station.Range:
		e.Say(p, "", "", "say again, range entry, in hot, off or complete")
	case station.Awacs:
		e.Say(p, "", "", "say again, bogey dope, picture, declare or vector")
	default:
		e.Say(p, "", "", "say again")
	}
}

// sideAnswer answers an understood message.
func (e *Engine) sideAnswer(c *sideCall) {
	p := c.p
	switch c.order {
	case "sayagain":
		if p.Last != "" {
			e.Say(p, "", "", "I say again, %s", model.StripAgain(p.Last))
			return
		}
		e.Say(p, "", "", "pass your message")
	case "ack":
	case "radiocheck":
		if c.svc == station.Guard {
			e.guard(p, c.order)
			return
		}
		e.Say(p, "", "", "%s", e.Readability(p))
	default:
		e.sideHandle(c)
	}
}

// sideHandle hands the request to the station called.
func (e *Engine) sideHandle(c *sideCall) {
	p, in := c.p, c.order
	switch c.svc {
	case station.Guard:
		if in == "mayday" && tactical.ReEject.MatchString(c.plain) && !e.lastAt.IsZero() {
			e.Ranges.MarkDown(e.LastPos)
		}
		e.guard(p, in)
	case station.Awacs:
		e.AwacsDesk.Answer(p, in, c.q.Norm)
	case station.Jtac:
		e.Ranges.Jtac(p, in)
	case station.Range:
		e.Ranges.RangeCtl(p, in)
	default:
		e.Carrier.Boat(p, in, c.plain)
	}
}

func (e *Engine) sideTick() {
	if e.Tr.Own == nil {
		return
	}
	e.LastPos, e.lastAt = e.Tr.Own.Pos, e.Now()
	for _, p := range e.Side {
		if !p.Contacted {
			continue
		}
		quiet := e.Now().Sub(p.LastAt) > config.Talk.Quiet
		switch p.ID {
		case station.Awacs:
			e.Ranges.AlertWatch(p, quiet)
			e.Tasks.MissionTick(p, quiet)
			e.AwacsDesk.AwacsWatch(p, quiet)
		case station.Boat:
			e.Carrier.BoatWatch(p, quiet)
		case station.Range:
			e.Ranges.RangeWatch(p, quiet)
		}
	}
}
