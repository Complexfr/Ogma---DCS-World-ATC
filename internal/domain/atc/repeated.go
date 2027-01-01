package atc

import (
	"slices"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/civil"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

var reThanks = phrase.RegexpMust(`\bthank`)

// repeated recognises a readback with nothing to correct or add, even when speech
// recognition has garbled part of it.
func (e *Engine) repeated(p *model.Pilot, q *nlu.Parsed) bool {
	if p.Last == "" || e.asks(p, q) {
		return false
	}
	if p.LastKind == "land" && q.Kind != "" && !sameKind(q.Kind, p.Kind) {
		return false // "full stop" after "cleared touch and go": a change
	}
	if e.Now().Sub(p.LastAt) > config.Talk.Answer {
		return e.recalled(p, q)
	}
	if e.wrongCode(p, q) || p.LastKind == "takeoff" && q.Intent == "takeoff" || e.wordForWord(p, q) {
		return true // "cleared for takeoff" may be garbled by the recognition
	}
	return e.repeatedInPart(p, q)
}

// asks: a real request, not one guessed from misheard words.
func (e *Engine) asks(p *model.Pilot, q *nlu.Parsed) bool {
	return q.Request && (q.Repaired == "" || strings.Contains(e.heard(p, q), "request"))
}

// repeatedInPart: some words come from the last instruction, or from an earlier one.
func (e *Engine) repeatedInPart(p *model.Pilot, q *nlu.Parsed) bool {
	switch q.Intent {
	case "negative", "sayagain", "mayday", "pan", "minfuel", "unable", "goaround", "standby", "cancel", "abortapp", "radiocheck", "hello":
		return false
	}
	if q.Intent == "squawking" && p.XP.Wait {
		return false // carrying out the instruction
	}
	return goodbyeWith(p, q) || e.saysNothingNew(p, q) || e.recalled(p, q)
}

// goodbyeWith: a goodbye with the numbers just given, "0077, goodbye". It asks for nothing, unlike
// "leaving frequency".
func goodbyeWith(p *model.Pilot, q *nlu.Parsed) bool {
	return q.Intent == "leave" && !reLeaving.MatchString(q.Norm) && echoes(q.Norm, p.Last)
}

var reLeaving = phrase.RegexpMust(`\b(?:leav\w*|request\w*|chang\w*)\b`)

// recalled recognises the readback of an earlier instruction: the pilot had asked something else in
// between, or was busy. It takes more words than for the last one.
func (e *Engine) recalled(p *model.Pilot, q *nlu.Parsed) bool {
	later := reLater.MatchString(q.Norm) // "when ready": not a report
	if !later && (reportable[q.Intent] || !oneOf(q.Intent, "", "ack", "taxi", "squawking", "altimeter", "regime", "level", "heading", "crossrwy")) {
		return false
	}
	if q.Runway != "" && p.Rwy != "" && q.Runway != p.Rwy { // wrong runway: to be corrected
		return false
	}
	if q.Intent == "squawking" && p.XP.Wait || !later && e.Truly(p, q) {
		return false
	}
	return slices.ContainsFunc(p.Recent, func(x model.Told) bool {
		if e.Now().Sub(x.At) > config.Talk.Recall {
			return false
		}
		words, same, other := e.echoed(p, x.Text, q.Norm)
		return other >= 3 && same*4 >= words*3 || q.Score < config.Hearing.Heard && startsNumber(q.Norm, x.Text)
	})
}

// startsNumber: only digits, which start like a number of the instruction, "132 the 70" for 132.0.
func startsNumber(said, told string) bool {
	l := strings.Fields(reFiller.ReplaceAllString(said, " "))
	return len(l) > 0 && len(l[0]) >= 3 && reNotDigit.ReplaceAllString(strings.Join(l, ""), "") == strings.Join(l, "") &&
		strings.Contains(" "+told, " "+l[0][:3])
}

// wrongCode corrects a transponder code read back with a mistake.
func (e *Engine) wrongCode(p *model.Pilot, q *nlu.Parsed) bool {
	if p.Code == "" || !strings.Contains(p.Last, "squawk "+p.Code) || !saysOtherCode(p, q.Norm) {
		return false
	}
	if e.Once(p, "code"+p.Code, config.Transponder.CorrectEvery) { // one correction is enough
		e.Say(p, "squawk", p.LastRwy, "negative, squawk %s", p.Code)
	}
	return true
}

// saysOtherCode: "squawk 0067", or only "0067", when ATC gave 0077. A number alone must look like
// the code, not to be a pressure or a frequency.
func saysOtherCode(p *model.Pilot, norm string) bool {
	if m := model.ReSaidCode.FindStringSubmatch(norm); m != nil {
		return m[1] != p.Code
	}
	l := civil.ReCode.FindAllString(norm, -1)
	return len(l) == 1 && l[0] != p.Code && !strings.Contains(p.Last, l[0]) && digitsOff(l[0], p.Code) == 1
}

// digitsOff counts the digits that differ between two codes of the same length.
func digitsOff(a, b string) (n int) {
	for i := range a {
		if a[i] != b[i] {
			n++
		}
	}
	return
}

// wordForWord: every useful word comes from the last instruction.
func (e *Engine) wordForWord(p *model.Pilot, q *nlu.Parsed) bool {
	if q.Intent == "mayday" || q.Intent == "minfuel" || reportable[q.Intent] && !strings.Contains(q.Norm, "report") {
		return false
	}
	words, same, _ := e.echoed(p, p.Last, q.Norm)
	return words >= 4 && same == words
}

// heard is what was said, not what was guessed.
func (e *Engine) heard(p *model.Pilot, q *nlu.Parsed) string {
	if q.Repaired == "" {
		return q.Norm
	}
	var r nlu.Parsed
	return nlu.Normalize(p.Said, p.Accepted(), e.F, &r)
}

// echo counts the useful words of a message, as echoed gives them.
type echo struct{ words, same, other int }

// saysNothingNew: the words heard come from the last instruction, and do not make a report.
func (e *Engine) saysNothingNew(p *model.Pilot, q *nlu.Parsed) bool {
	var n echo
	n.words, n.same, n.other = e.echoed(p, p.Last, e.heard(p, q))
	if q.Intent == "" && reThanks.MatchString(q.Norm) && n.words < 3 {
		return true
	}
	if q.Runway != "" && strings.Contains(q.Norm, "runway") && p.LastRwy != "" && q.Runway != p.LastRwy {
		return false // wrong runway: to be corrected
	}
	if n.other >= 3 && n.same*10 >= n.words*9 {
		return true // the whole instruction, word for word
	}
	if e.Truly(p, q) {
		return false // they really are there: it is a report
	}
	return promisesReport(p, q) || mostlyEchoed(q, n)
}

// promisesReport: the pilot repeats what they were told to report later.
func promisesReport(p *model.Pilot, q *nlu.Parsed) bool {
	if reLater.MatchString(q.Norm) && reLaterAsk.MatchString(p.Last) {
		return true
	}
	return desk.ReTold.MatchString(q.Norm) && desk.ReTold.MatchString(p.Last) // "will report operations complete"
}

// mostlyEchoed: enough words come from the instruction. The surer the request heard, the
// more it takes to dismiss it.
func mostlyEchoed(q *nlu.Parsed, n echo) bool {
	most := n.same*4 >= n.words*3
	switch {
	case n.words == 0 || oneOf(q.Intent, "freqq", "transq", "codeq"):
		return false
	case q.Score < config.Hearing.Heard:
		return n.same >= 3 || n.same == n.words && n.words > 1
	case q.Score < config.Hearing.Sure:
		return n.same >= 2 && most
	case q.Intent == "opsdone" || reportable[q.Intent]:
		return n.other >= 1 && most // they also repeat the rest of the instruction
	}
	return n.other >= 2 && most
}
