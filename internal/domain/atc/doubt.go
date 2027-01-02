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

// choices are the requests that may be proposed to the pilot now: the catalogue allows it, and the
// flight does not make them absurd.
func (e *Engine) choices(p *model.Pilot) (l []string) {
	prior := e.Prior(p)
	for in, x := range phrase.Intents {
		if x.Aid && prior[in] >= 0 {
			l = append(l, in)
		}
	}
	slices.Sort(l)
	return l
}

// doubtful hands over a message that was not understood. True if somebody looks for its meaning: ATC
// says nothing until Settle.
func (e *Engine) doubtful(m *message) bool {
	p := m.p
	if e.Doubt == nil || p.XP.Wait || p.Emerg > 0 || station.EnRoute(p.Svc) || station.IsSide(p.Svc) {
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
// asks its usual question. It returns false, and says nothing, if the pilot has moved on.
func (e *Engine) Settle(d desk.Doubt, in string) bool {
	p := d.P
	if e.Pilots[p.ID] != p || e.F.Main() != d.Field || p.Svc != d.Svc || !p.TalkAt.Equal(d.At) {
		return false
	}
	p.Pre = d.Pre
	defer func() { p.Pre = "" }()
	if p.Msgs != d.Msgs || p.Emerg > 0 || !slices.Contains(d.Choices, in) || !slices.Contains(e.choices(p), in) {
		e.askAgain(p, d.Q) // nothing to propose, or ATC has said something else meanwhile
		return true
	}
	q := d.Q
	q.Intent, q.Score, q.Aided = in, config.Hearing.Heard, true
	p.Confirm = &q
	e.Say(p, "", "", "confirm %s", phrase.Intents[in].Ask)
	return true
}
