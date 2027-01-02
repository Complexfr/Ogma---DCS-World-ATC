package atc

import (
	"fmt"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

var reYes = phrase.RegexpMust(`\b(?:affirm\w*|confirm\w*|agreed?|yes|yeah|yep|correct|that is right|roger)\b`)

// message is a transmission being understood: the steps of hear complete it.
type message struct {
	p    *model.Pilot
	text string
	q    nlu.Parsed
}

// hear understands a transmission and answers it.
func (e *Engine) hear(p *model.Pilot, text string) nlu.Parsed {
	m := &message{p: p, text: text}
	if s := e.InfoCheck(text); s != "" {
		p.Pre = s
		m.text = desk.ReWithInfo.ReplaceAllString(text, "")
		defer func() { m.p.Pre = "" }()
	}
	m.q = nlu.Parse(m.text, p.Accepted(), e.Prior(p), e.F)
	if e.Ground.RunwayClear(p, m.q) {
		return m.q
	}
	e.settle(m)
	enroute(m)
	if e.heardAside(m) {
		return m.q
	}
	e.Objected(m.p, m.q.Intent)
	first := m.p.New
	if first && e.frequencyBack(m) {
		return m.q
	}
	goodDay(m)
	m.p.New = false
	if first {
		m.q = e.checkin(m.p, m.q)
	}
	if m.p.Confirm != nil && e.confirmed(m) {
		return m.q
	}
	if e.readBackOnly(m) || e.staysSilent(m) || e.asksAgain(m) {
		return m.q
	}
	e.carryOut(m)
	return m.q
}

// frequencyBack: a readback of "contact ... on 129.2" heard on the new frequency, too late. The first
// call is still to come.
func (e *Engine) frequencyBack(m *message) bool {
	p := m.p
	return p.LastKind == "contact" && e.Now().Sub(p.LastAt) < config.Talk.Echo && m.q.Score < config.Hearing.Heard && !m.q.Request &&
		m.q.Station == nil && m.q.Svc == "" && startsNumber(reWords.ReplaceAllString(m.q.Norm, ""), p.Last)
}

// reWords: what is not a digit, when a frequency is misheard ("129 odd similar 2").
var reWords = phrase.RegexpMust(`\b[a-z_]+\b`)

// goodDay: "good day" is a greeting, not a goodbye, while nothing has been understood yet on the
// frequency.
func goodDay(m *message) {
	if m.q.Intent == "leave" && m.p.Misses > 0 && m.p.Phase != model.PhLeft && strings.Contains(m.q.Norm, "good day") && !reParting.MatchString(m.q.Norm) {
		m.q.Intent, m.q.Score = "hello", 1
	}
}

var reParting = phrase.RegexpMust(`\b(?:bye|leav\w*|chang\w*|switch\w*|frequency)\b`)

// settle finds the airfield, the callsign and the runway the message is about.
func (e *Engine) settle(m *message) {
	if s := m.q.Station; s != nil && s != e.F.Main() && e.Called(s) {
		// The pilot calls another airfield: its runways and points change.
		e.SetField(s)
		m.p = e.Pilot(m.p.ID, m.p.Callsign)
		m.q = nlu.Parse(m.text, m.p.Accepted(), e.Prior(m.p), e.F)
	}
	p, q := m.p, &m.q
	if q.Callsign != "" {
		p.Callsign = q.Callsign // ATC answers with the callsign used
	}
	if q.Intent == "crossrwy" && e.Ground.OnRoute(p, q.Runway) {
		return // a runway on the way is not a change of runway
	}
	if s := e.F.StripOf(q.Runway); s != nil && e.F.Runway(q.Runway) == "" && (q.Request || p.Phase == model.PhNew || p.Phase == model.PhStart || p.Phase == model.PhInbound || p.Phase == model.PhLeft) {
		e.Strips.SetStrip(s)
	}
	if r := e.F.Runway(q.Runway); r != "" {
		q.Runway = r
	}
}

// enroute reads a first call in long form, "VFR from Batumi to Kutaisi, 5000 feet": an en-route
// position needs the flight rules, flight information needs nothing.
func enroute(m *message) {
	if m.q.Score >= config.Hearing.Heard || m.p.Confirm != nil {
		return
	}
	_, rule := model.RegimeOf(m.q.Norm)
	switch {
	case m.p.Svc == station.Info && m.p.Served != m.p.Zone && m.p.Zone != nil && m.q.Norm != "":
		m.q.Intent, m.q.Score = "fis", 1
	case station.EnRoute(m.p.Svc) && rule != "":
		m.q.Intent, m.q.Score = "regime", 1
	}
}

// heardAside handles what is not a request to this position: channel change,
// authentication, transmission already answered.
func (e *Engine) heardAside(m *message) bool {
	p := m.p
	if e.PresetTalk(p, m.q.Norm, m.text, e.Said) {
		p.Contacted = true
		return true
	}
	if p.Svc == station.Military {
		raw := m.text
		if e.Said != "" {
			raw = e.Said
		}
		if done, _ := e.Codes.AuthHear(p, station.Military, raw, m.q.Intent, func() { e.hear(p, m.text) }); done {
			p.Contacted = true
			return true
		}
	}
	return e.Caught(p, m.q.Norm)
}

// confirmed handles the answer to "confirm ...?". False if there is still a request to
// handle: the one just confirmed, or a new one.
func (e *Engine) confirmed(m *message) bool {
	p, q := m.p, &m.q
	c, waits := *p.Confirm, p.Asks(e.Now()) != nil
	p.Confirm = nil
	if c.Aided {
		return waits && e.proposed(m, c)
	}
	yes := e.saysYes(p, c, *q)
	if q.Intent == "sayagain" || !yes && q.Score < config.Hearing.Heard && !q.Request && p.Misses < 2 && phrase.Intents[c.Intent].Ask != "" {
		p.Misses++
		p.Confirm = &c // question still pending
		e.Say(p, "", "", "confirm %s", phrase.Intents[c.Intent].Ask)
		return true
	}
	if yes {
		m.q = e.accepted(p, c, q.Intent)
		return false
	}
	if q.Intent == "negative" || refuses(*q, c.Intent) {
		if !c.Guess {
			e.Learn(p, c.Norm, c.Intent, -config.Hearing.LessonSure)
		}
		e.Say(p, "", "", "roger, say your request")
		return true
	}
	return false
}

// saysYes: the message confirms the request c, maybe with something more: "confirm overhead break, say
// altitude".
func (e *Engine) saysYes(p *model.Pilot, c, q nlu.Parsed) bool {
	if strings.HasPrefix(q.Norm, "confirm ") && phrase.Intents[c.Intent].Ask != "" && strings.Contains(q.Norm, phrase.Intents[c.Intent].Ask) {
		if q.Intent == "altq" {
			p.Pre = e.circuitHeight() + ", "
		}
		return true
	}
	if nlu.Refuses(q.Norm) {
		return false
	}
	return oneOf(q.Intent, "affirm", "ack", c.Intent) || shortYes(q)
}

// shortYes tells whether a few words hold a yes, and no request: "confirm QNH" asks for the QNH.
func shortYes(q nlu.Parsed) bool {
	return q.Score < config.Hearing.Sure && len(strings.Fields(q.Norm)) < 5 && reYes.MatchString(q.Norm)
}

// accepted learns from a yes, and returns the request it confirms.
func (e *Engine) accepted(p *model.Pilot, c nlu.Parsed, answer string) nlu.Parsed {
	w := config.Hearing.LessonSure
	if answer == "ack" || c.Guess || c.Aided {
		w = 1 // vague answer, or question that does not come from the words understood
	}
	e.Learn(p, c.Norm, c.Intent, w)
	p.Unclear = nil
	if c.Guess {
		c.Norm = "" // the misheard words say nothing about the request
	}
	c.Score = 1
	return c
}

// readBackOnly recognises a readback of the last instruction: nothing to answer, or
// just a correction.
func (e *Engine) readBackOnly(m *message) bool {
	p := m.p
	if e.SaidHere(p) && e.checkBack(p, &m.q) {
		return true
	}
	if p.LastKind == "clearance" && e.Now().Sub(p.LastAt) < config.Talk.ClearanceReadback && e.Instruments.ClearanceReadback(p, &m.q) {
		return true
	}
	if e.Strips.Waits(p, m.q) {
		return true
	}
	if e.repeated(p, &m.q) {
		p.Misses, p.Contacted = 0, true
		return true // readback: nothing to answer
	}
	return false
}

// staysSilent notes the size of the flight, then recognises the garbled messages that
// need no answer.
func (e *Engine) staysSilent(m *message) bool {
	p, q := m.p, &m.q
	if m := reFlight.FindStringSubmatch(q.Norm); m != nil {
		fmt.Sscan(m[1]+m[2], &p.Flight)
		p.Split = false
	}
	if q.Score < config.Hearing.Heard && reOnlyRwy.MatchString(q.Norm) && p.LastRwy != "" && e.Now().Sub(p.LastAt) < config.Talk.Answer {
		q.Intent, q.Score = "ack", 1
	}
	if p.LastKind == "contact" && e.Now().Sub(p.LastAt) < config.Talk.EchoSure && !q.Request && (q.Score < config.Hearing.Heard || oneOf(q.Intent, "leave", "ack", "position")) {
		return true // readback of the frequency change
	}
	if q.Score >= config.Hearing.Heard {
		return false
	}
	if !q.Request && e.Now().Sub(p.LastAt) < config.Talk.Echo && echoes(q.Norm, p.Last) {
		return true // readback reduced to the numbers: heading, altitude, runway
	}
	return p.IFR.Talk // vectoring in progress: do not cut it off
}

// asksAgain questions the pilot when the request is not clear enough to be carried out.
func (e *Engine) asksAgain(m *message) bool {
	p, q := m.p, m.q
	if q.Score < config.Hearing.Heard {
		e.unclear(m)
		return true
	}
	if q.Score < config.Hearing.Sure && phrase.Intents[q.Intent].Ask != "" {
		e.Miss(p, m.text, q.Norm)
		if q.Learned || !e.reproposed(p, q) && !e.doubtful(m) { // a phrase already confirmed is not asked elsewhere
			e.confirm(p, q)
		}
		return true
	}
	return false
}

// confirm asks the pilot whether the request q is the right one.
func (e *Engine) confirm(p *model.Pilot, q nlu.Parsed) {
	p.Confirm = &q
	e.Say(p, "", "", "confirm %s", phrase.Intents[q.Intent].Ask)
	q.Asked = p.Msgs
}

// unclear handles a message that was not understood. ATC stays silent while somebody else looks for its
// meaning: Settle then speaks.
func (e *Engine) unclear(m *message) {
	p, q := m.p, m.q
	p.Misses++
	e.Miss(p, m.text, q.Norm)
	e.NotGot(p, q.Norm)
	if !e.reproposed(p, q) && !e.doubtful(m) {
		e.askAgain(p, q)
	}
}

// askAgain asks for a message that was not understood, with the most useful question.
func (e *Engine) askAgain(p *model.Pilot, q nlu.Parsed) {
	ask, guess := e.question(p, q)
	switch {
	case p.XP.Wait && e.Now().Sub(p.LastAt) < config.Talk.Echo:
		e.Say(p, "squawk", "", "say again, squawk %s ident", p.Code)
	case p.LastKind != "" && e.Now().Sub(p.LastAt) < config.Talk.Silent && q.Norm == "":
		// callsign alone after a clearance: acknowledgement
	case ask != "" && p.Misses < 3:
		if guess != "" {
			p.Confirm = &nlu.Parsed{Intent: guess, Score: 1, Callsign: q.Callsign, Runway: q.Runway, Kind: q.Kind, Norm: q.Norm, Guess: true}
		}
		e.Say(p, "", "", "%s", ask)
	case p.Misses > 1:
		e.Say(p, "", "", "I did not understand your request, use short phrases and say again")
	default:
		e.Say(p, "", "", "say again")
	}
}

// carryOut answers an understood message.
func (e *Engine) carryOut(m *message) {
	p, q := m.p, &m.q
	p.Misses = 0
	p.Contacted = true
	if q.Learned {
		p.Taught = nlu.Taught{Norm: q.Norm, In: q.Intent, At: e.Now()}
	} else if q.Intent != "hello" && q.Intent != "ack" {
		e.Understood(p, q.Intent)
	}
	if e.readback(p, q) {
		return
	}
	if p.Svc == station.Tower && p.From == station.Approach && arriving(p, q.Intent) {
		e.Vectors.Arrival(p, *q) // tower takes over, without sending back to approach
		return
	}
	switch q.Intent {
	case "noxp":
		e.Transponder.ModeOut(p, *q)
		return
	case "squawking":
		e.squawking(p, *q)
		return
	}
	if station.EnRoute(p.Svc) && announcesRules(q) {
		q.Intent, q.Score = "regime", 1 // "Rostov Control, Colt 1-1, VFR"
	}
	if e.Regimes.Identify(p, *q) {
		return
	}
	e.route(p, *q)
	p.Pre = ""
}

// arriving: first message to the tower of an aircraft sent by approach.
func arriving(p *model.Pilot, intent string) bool {
	return oneOf(intent, "vectors", "ifr", "hello") || p.Phase == model.PhPattern && oneOf(intent, "inbound", "landing")
}

// announcesRules: the message only gives the flight rules, civil or military, VFR or IFR.
func announcesRules(q *nlu.Parsed) bool {
	_, rule := model.RegimeOf(q.Norm)
	return rule != "" && (q.Intent == "hello" || q.Intent == "ifr" && rule == station.Visual || q.Intent == "")
}
