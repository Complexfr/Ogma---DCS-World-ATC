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
	prior, o := e.Prior(p), e.Track(p)
	for in, x := range phrase.Intents {
		if x.Aid && prior[in] >= 0 && (x.Where == "" || o == nil || o.Ground == (x.Where == phrase.OnGround)) {
			l = append(l, in)
		}
	}
	slices.Sort(l)
	return l
}

// reproposed asks again about the request the pilot has already confirmed for these words: they are not asked
// elsewhere twice. False if there is none.
func (e *Engine) reproposed(p *model.Pilot, q nlu.Parsed) bool {
	in := e.agreed[q.Norm]
	if in == "" || !slices.Contains(e.choices(p), in) {
		return false
	}
	q.Intent, q.Score, q.Aided = in, config.Hearing.Heard, true
	e.confirm(p, q)
	return true
}

// remember keeps the request confirmed for these words until the session ends, in memory only: the lessons
// do not hold every phrase, and the player may have turned them off.
func (e *Engine) remember(norm, in string) {
	if e.agreed == nil || len(e.agreed) >= config.Aid.Agreed {
		e.agreed = map[string]string{}
	}
	e.agreed[norm] = in
}

// doubtful hands over a message whose request is not sure. True if somebody looks for its meaning: ATC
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
	q := d.Q
	switch {
	case q.Score >= config.Hearing.Heard && (in == "" || in == q.Intent):
		e.confirm(p, q) // what the rules had understood
	case in == "":
		e.askAgain(p, q)
	default:
		q.Intent, q.Score, q.Aided = in, config.Hearing.Heard, true
		e.confirm(p, q)
	}
	return true
}

// proposed handles the answer to a proposal c of a language model. Only a plain yes of the pilot, in answer
// to the question, carries it out. False if there is still a request to handle: the one accepted, or what has
// just been said.
func (e *Engine) proposed(m *message, c nlu.Parsed) bool {
	p, q := m.p, m.q
	yes := saysOnlyYes(q, c.Intent)
	switch {
	case urgent(q) || nlu.Declares(m.text) || nlu.Distress(m.text) && !yes:
		m.q = emergencyOnly(q)
		return false
	case refuses(q, c.Intent):
		e.Learn(p, c.Norm, c.Intent, -config.Hearing.LessonSure)
		delete(e.agreed, c.Norm)
		e.Say(p, "", "", "roger, say your request")
		return true
	case e.ByCrew || yes && !p.Answers(e.Began): // not from the pilot, or said before hearing the question
		p.Confirm = &c
		return yes || saysNothing(q)
	case yes && !slices.Contains(e.choices(p), c.Intent): // the aircraft has taken off, or landed, since
		e.Say(p, "", "", "say your request")
		return true
	case yes:
		e.remember(c.Norm, c.Intent)
		m.q = e.accepted(p, c, q.Intent)
		return false
	case p.Misses < 2 && saysNothing(q):
		p.Misses++
		e.confirm(p, c)
		return true
	}
	return false
}

// emergencyOnly drops the yes of "affirm, both engines out": it must not hide the rest.
func emergencyOnly(q nlu.Parsed) nlu.Parsed {
	if oneOf(q.Intent, "affirm", "ack") {
		q.Intent, q.Score = "", 0
	}
	return q
}

var (
	reYesWords = phrase.RegexpMust(`\b(?:affirm\w*|confirm|confirmed|agreed?|yes|yeah|yep|correct|positive)\b`)
	rePolite   = phrase.RegexpMust(`\b(?:that|thats|is|it|s|we|i|do|sir|maam|madam|please|roger)\b`)
)

// saysOnlyYes tells whether a message says yes to "confirm ...?", and nothing else: "affirm", "yes sir",
// "affirm, taxi". "Roger" alone may answer something else, "confirm QNH" asks for something else.
func saysOnlyYes(q nlu.Parsed, in string) bool {
	if nlu.Refuses(q.Norm) || !reYesWords.MatchString(q.Norm) {
		return false
	}
	rest := nlu.Joined(rePolite.ReplaceAllString(reYesWords.ReplaceAllString(q.Norm, " "), " "))
	return rest == "" || rest == nlu.Joined(nlu.PlainText(phrase.Intents[in].Ask))
}

// refuses tells whether a message turns down the request in, and asks for nothing else.
func refuses(q nlu.Parsed, in string) bool {
	return nlu.Refuses(q.Norm) && (oneOf(q.Intent, "negative", "unable", "notready", "disregard", "affirm", in) || q.Score < config.Hearing.Heard)
}

// saysNothing: neither yes, nor no, nor a request.
func saysNothing(q nlu.Parsed) bool {
	return oneOf(q.Intent, "ack", "affirm", "sayagain") || q.Score < config.Hearing.Heard && !q.Request
}
