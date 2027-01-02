package atc

import (
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// How Concerns recognised that a message is for the controllers.
const (
	ByEmergency = "emergency" // it is a mayday or a pan pan, unless nobody listens to the radio used
	ByQuestion  = "question"  // it answers the question ATC has just asked
	ByName      = "name"      // it names an airfield or a position
	ByReadback  = "readback"  // it reads back the last instruction
	ByFrequency = "frequency" // a position listens to the radio used
	ByCallsign  = "callsign"  // it gives the callsign, and a clear request
)

// Concerns tells whether a message transcribed by another program of this PC is for the controllers, and
// by which sign; empty if it is not (docs/adr/0013). tuned are the frequencies of the radio used, nil if
// that radio is unknown. exact: the other program has a command for these very words, and only a message
// plainly for ATC is taken from it. Nothing changes here: the message may go elsewhere.
func (e *Engine) Concerns(p *model.Pilot, text string, tuned []float64, exact bool) string {
	defer func(s string) { e.Said = s }(e.Said)
	text = e.English(text)
	q := nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)
	switch {
	case e.calls(q, text, exact) && e.mayHear(tuned):
		return ByEmergency
	case e.answers(p, q, exact):
		return ByQuestion
	case namesUs(q, text, exact):
		return ByName
	case exact:
		return ""
	case p.Due(e.Now()) && e.givesBackSome(p, q):
		return ByReadback
	case len(e.Listeners(tuned)) > 0:
		return ByFrequency
	case tuned == nil && opensWith(text, q.Callsign) && q.Score >= config.Hearing.Sure && e.Addressed(text) == "":
		return ByCallsign
	}
	return ""
}

// calls tells whether a message is an emergency for ATC. The word repaired by ear, or the name of a command,
// "eject flares", is not enough to take the words of another program.
func (e *Engine) calls(q nlu.Parsed, text string, exact bool) bool {
	return nlu.Declares(text) || !exact && urgent(q) && q.Repaired == ""
}

// urgent tells whether a message is a mayday or a pan pan.
func urgent(q nlu.Parsed) bool {
	return oneOf(q.Intent, "mayday", "pan") && q.Score >= config.Hearing.Heard
}

// mayHear tells whether a position listens to one of these frequencies, or may do so if they are unknown.
func (e *Engine) mayHear(tuned []float64) bool { return tuned == nil || len(e.Listeners(tuned)) > 0 }

// answers tells whether a message answers the question ATC has asked, and that was heard before it began. exact: a
// plain yes or no only.
func (e *Engine) answers(p *model.Pilot, q nlu.Parsed, exact bool) bool {
	c := p.Asks(e.Now())
	if c == nil || !e.Began.IsZero() && !p.Answers(*c, e.Began) {
		return false
	}
	if nlu.SaysYes(q, c.Intent) || nlu.SaysNo(q, c.Intent) {
		return true
	}
	return !exact && (oneOf(q.Intent, "affirm", "negative", "ack", "sayagain", c.Intent))
}

// namesUs tells whether a message calls an airfield or a position. "Ground" alone is not enough: the
// ground crew of DCS is called that way too.
func namesUs(q nlu.Parsed, text string, exact bool) bool {
	if q.Station != nil {
		return !exact || q.Svc != "" || strings.Contains(nlu.Joined(nlu.PlainText(text)), nlu.Joined(q.Station.Name))
	}
	if q.Svc == station.Ground {
		return q.Callsign != "" || !reGroundCrew.MatchString(nlu.PlainText(text)) && q.Score >= config.Hearing.Sure
	}
	return q.Svc != ""
}

var reGroundCrew = phrase.RegexpMust(`\bground (?:crew|chief|power|air|supply|electric\w*|unit|personnel|staff)\b`)

// opensWith tells whether a message starts with the callsign. After another word, "Forge, Colt 1-1", it
// calls somebody else.
func opensWith(text, callsign string) bool {
	w := strings.Fields(nlu.PlainText(callsign))
	return len(w) > 0 && strings.HasPrefix(nlu.PlainText(text)+" ", w[0]+" ")
}

// givesBackSome tells whether a message reads back the last instruction, even in part, or
// acknowledges it.
func (e *Engine) givesBackSome(p *model.Pilot, q nlu.Parsed) bool {
	if q.Intent == "ack" || echoes(q.Norm, p.Last) {
		return true
	}
	words, same, _ := e.echoed(p, p.Last, q.Norm)
	return same >= 2 && same*2 >= words
}
