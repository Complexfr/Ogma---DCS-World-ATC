package atc

import (
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// confirmed handles the answer to "confirm ...?". Only a whole message that says yes carries the request out
// (docs/adr/0015). False if there is still something to handle: the request just confirmed, or what has been said
// instead.
func (e *Engine) confirmed(m *message) bool {
	p, q := m.p, m.q
	c, waits := *p.Confirm, p.Asks(e.Now()) != nil
	p.Confirm = nil
	yes := e.saysYes(m, c)
	switch {
	case !waits:
		return false // the question is over: what has been said stands by itself
	case nlu.ActOf(q.Intent) == nlu.Emergency || !yes && (nlu.Declares(m.text) || nlu.Distress(m.text)):
		m.q = emergencyOnly(q)
		return false
	case !yes && (m.as == nlu.Refusal || nlu.SaysNo(q, c.Intent)):
		e.turnedDown(p, c)
		return true
	case yes:
		return !e.agreed(m, c)
	case e.ByCrew && c.Aided: // somebody else talks meanwhile: the pilot may still answer
		p.Confirm = &c
		return saysNothing(q)
	case p.Misses < 2 && saysNothing(q) && phrase.Intents[c.Intent].Ask != "":
		p.Misses++
		e.confirm(p, c)
		return true
	}
	return false
}

// agreed handles a yes to the question c. True if the request is carried out.
func (e *Engine) agreed(m *message, c nlu.Parsed) bool {
	p := m.p
	switch {
	case !e.maySayYes(p, c): // not from the pilot, or said before the question was heard
		p.Confirm = &c
		if !e.ByCrew && p.Began(c) && phrase.Intents[c.Intent].Ask != "" { // they talked over it
			e.confirm(p, c)
		}
		return false
	case c.Aided && !e.fits(p, c.Intent): // the aircraft has taken off, or landed, since
		e.Say(p, "", "", "say your request")
		return false
	}
	m.q = e.accepted(m, c)
	return true
}

// turnedDown forgets a request that the pilot has refused.
func (e *Engine) turnedDown(p *model.Pilot, c nlu.Parsed) {
	if !c.Guess {
		e.Learn(p, c.Norm, c.Intent, -config.Hearing.LessonSure)
	}
	e.Agreed.Forget(c.Norm)
	e.Say(p, "", "", "roger, say your request")
}

// maySayYes tells whether a yes counts: for what was guessed, it comes from the pilot, and never from somebody who
// began to speak before the question was heard.
func (e *Engine) maySayYes(p *model.Pilot, c nlu.Parsed) bool {
	if c.Aided {
		return !e.ByCrew && p.Answers(c, e.Began)
	}
	return e.Began.IsZero() || p.Answers(c, e.Began)
}

// saysYes: the message confirms the request c, maybe with a question: "confirm overhead break, say altitude".
func (e *Engine) saysYes(m *message, c nlu.Parsed) bool {
	if m.as == nlu.Answer {
		return true
	}
	named := m.q
	named.Norm = nlu.AfterName(named.Norm)
	if m.as != "" || strings.HasSuffix(strings.TrimSpace(m.text), "?") || !nlu.SaysYes(m.q, c.Intent) && (c.Aided || !nlu.SaysYes(named, c.Intent)) {
		return false
	}
	if m.q.Intent == "altq" {
		m.p.Pre = e.circuitHeight() + ", "
	}
	return true
}

// emergencyOnly drops the yes of "affirm, both engines out": it must not hide the rest.
func emergencyOnly(q nlu.Parsed) nlu.Parsed {
	if oneOf(q.Intent, "affirm", "ack") {
		q.Intent, q.Score = "", 0
	}
	return q
}

// saysNothing: neither yes, nor no, nor a request. "Do I confirm" asks for the question again.
func saysNothing(q nlu.Parsed) bool {
	return oneOf(q.Intent, "ack", "affirm", "sayagain") || !q.Request && (q.Score < config.Hearing.Heard || q.Score < config.Hearing.Sure && strings.Contains(q.Norm, "confirm"))
}

// accepted learns from a yes, and returns the request it confirms.
func (e *Engine) accepted(m *message, c nlu.Parsed) nlu.Parsed {
	w := config.Hearing.LessonSure
	if c.Guess || c.Aided {
		w = 1 // the question does not come from the words understood
	}
	if c.Aided {
		e.Agreed.Keep(c.Norm, c.Intent)
	}
	e.Learn(m.p, c.Norm, c.Intent, w)
	m.p.Unclear = nil
	if c.Guess {
		c.Norm = "" // the misheard words say nothing about the request
	}
	if m.q.Runway != "" {
		c.Runway = m.q.Runway // "affirm, runway 31"
	}
	c.Score, c.Plain = 1, true
	return c
}

// guarded keeps a request from being carried out when some of its words are not explained: they may turn it round,
// delay it, or speak of somebody else (docs/adr/0015). Every request goes through here.
func (e *Engine) guarded(m *message) bool {
	p, q := m.p, m.q
	if q.Learned && !e.fits(p, q.Intent) { // learned on the ground, said in flight
		e.askAgain(p, q)
		return true
	}
	if q.Plain || nlu.ActOf(q.Intent) != nlu.Request || !m.wary && (q.Learned || nlu.Weigh(q).Clear() || nlu.Knows(q.Norm, q.Intent)) {
		return false
	}
	p.Misses++
	if phrase.Intents[q.Intent].Ask == "" || p.Misses > 2 {
		e.askAgain(p, q)
		return true
	}
	e.doubt(m)
	return true
}

// doubt has a request confirmed, maybe after somebody else has looked for a better one.
func (e *Engine) doubt(m *message) {
	if m.q.Learned || e.Read != nil || !e.reproposed(m.p, m.q) && !e.doubtful(m) { // a phrase already confirmed is not asked elsewhere
		e.confirm(m.p, m.q)
	}
}

// confirm asks the pilot whether the request q is the right one.
func (e *Engine) confirm(p *model.Pilot, q nlu.Parsed) {
	e.Say(p, "", "", "confirm %s", phrase.Intents[q.Intent].Ask)
	q.Asked = p.Msgs
	p.Confirm = &q
}
