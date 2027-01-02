package atc

import (
	"ogma/internal/config"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// readAs applies what another program has understood of the message (docs/adr/0014): what it does, and which request
// it is. The values, a runway or a level, always come from the words, and an emergency or a refusal found in
// them is never lost.
func (e *Engine) readAs(m *message) {
	r := e.Read
	if r == nil || nlu.Declares(m.text) {
		return
	}
	own := nlu.ActOf(m.q.Intent)
	if m.q.Score < config.Hearing.Heard {
		own = ""
	}
	switch {
	case own == nlu.Emergency:
	case r.Act == nlu.Emergency:
		takeAs(m, doing(r.Intent, nlu.Emergency, "mayday"))
	case r.Act == nlu.Refusal:
		m.as = nlu.Refusal
		if own != nlu.Refusal {
			takeAs(m, doing(r.Intent, nlu.Refusal, "disregard"))
		}
	case own == nlu.Refusal && r.Act != nlu.Request: // the words say no: they are believed
	case r.Act == nlu.Answer:
		if m.as = nlu.Answer; m.p.Asks(e.Now()) == nil {
			takeAs(m, "affirm")
		}
	case r.Act == nlu.Readback && !m.q.Request:
		m.as, m.wary = nlu.Readback, true
	default:
		e.readRequest(m)
	}
}

// readRequest takes the request or the question found by the other program. Without one, what the rules find is
// confirmed before it is carried out.
func (e *Engine) readRequest(m *message) {
	r := e.Read
	_, known := phrase.Intents[r.Intent]
	if m.wary = true; !known || r.Act != nlu.Request && r.Act != nlu.Question || !e.fits(m.p, r.Intent) {
		return
	}
	takeAs(m, r.Intent)
	if r.Sure && nlu.ActOf(r.Intent) == r.Act && !nlu.Refuses(m.q.Norm) {
		m.q.Plain = true
		return
	}
	m.q.Score, m.q.Aided = config.Hearing.Heard, true
}

// takeAs changes the request, and keeps the values read in the words.
func takeAs(m *message, in string) {
	m.q.Intent, m.q.Score, m.q.Learned, m.q.Aided = in, 1, false, false
}

// doing gives the intent if it does this act, otherwise the usual one.
func doing(intent string, act nlu.Act, usual string) string {
	if nlu.ActOf(intent) == act {
		return intent
	}
	return usual
}
