package atc

import (
	"slices"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// fits tells whether a request makes sense where the aircraft is, on the ground or in flight.
func (e *Engine) fits(p *model.Pilot, in string) bool {
	o, where := e.Track(p), phrase.Intents[in].Where
	return o == nil || where == "" || o.Ground == (where == phrase.OnGround)
}

// choices are the requests that may be proposed to the pilot now: the catalogue allows it, and the
// flight does not make them absurd.
func (e *Engine) choices(p *model.Pilot) (l []string) {
	prior := e.Prior(p)
	for in, x := range phrase.Intents {
		if x.Aid && prior[in] >= 0 && e.fits(p, in) {
			l = append(l, in)
		}
	}
	slices.Sort(l)
	return l
}

// reproposed asks again about the request the pilot has already confirmed for these words, or asks another question
// if it makes no sense any more: they are not asked elsewhere twice. False if there is none.
func (e *Engine) reproposed(p *model.Pilot, q nlu.Parsed) bool {
	in := e.Agreed.Find(q.Norm)
	if in == "" {
		return false
	}
	if !slices.Contains(e.choices(p), in) {
		in = ""
	}
	e.propose(p, q, in)
	return true
}

// propose asks the pilot about the request in, empty if there is none, rather than about what the rules had
// understood.
func (e *Engine) propose(p *model.Pilot, q nlu.Parsed, in string) {
	switch {
	case in != "" && in != q.Intent:
		q.Intent, q.Score, q.Aided = in, config.Hearing.Heard, true
		e.confirm(p, q)
	case q.Score >= config.Hearing.Heard && phrase.Intents[q.Intent].Ask != "":
		e.confirm(p, q) // what the rules had understood
	default:
		e.askAgain(p, q)
	}
}

// doubtful hands over a message whose request is not sure. True if somebody looks for its meaning: ATC
// says nothing until Settle.
func (e *Engine) doubtful(m *message) bool {
	p := m.p
	if e.Doubt == nil || e.Read != nil || p.XP.Wait || p.Emerg > 0 || station.EnRoute(p.Svc) || station.IsSide(p.Svc) {
		return false
	}
	d := desk.Doubt{P: p, Q: m.q, Heard: m.text, Choices: e.choices(p), Pre: p.Pre, At: p.TalkAt, Msgs: p.Msgs, Svc: p.Svc, Field: e.F.Main()}
	if e.Said != "" {
		d.Heard = e.Said
	}
	if !nlu.MayAsk(m.q.Norm, d.Heard) || len(d.Choices) == 0 {
		return false
	}
	if o := e.Track(p); o != nil {
		d.Ground, d.Air = o.Ground, !o.Ground
	}
	if !e.Doubt(d) {
		return false
	}
	p.Pre = "" // Settle says it
	return true
}

// Settle ends a doubt. in is the request proposed, empty if there is none: ATC asks to confirm it, or
// asks the question it had by itself. It returns false, and says nothing, if the pilot has moved on.
func (e *Engine) Settle(d desk.Doubt, in string) bool {
	p := d.P
	if e.Pilots[p.ID] != p || e.F.Main() != d.Field || p.Svc != d.Svc || !p.TalkAt.Equal(d.At) {
		return false
	}
	p.Pre = d.Pre
	defer func() { p.Pre = "" }()
	if p.Msgs != d.Msgs || p.Emerg > 0 || !slices.Contains(d.Choices, in) || !slices.Contains(e.choices(p), in) {
		in = "" // nothing to propose, or ATC has said something else meanwhile
	}
	e.propose(p, d.Q, in)
	return true
}
