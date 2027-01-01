package atc

import (
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

var reThanks = phrase.RegexpMust(`\bthank`)

// repeated recognises a readback with nothing to correct or add, even when speech
// recognition has garbled part of it.
func (e *Engine) repeated(p *model.Pilot, q *nlu.Parsed) bool {
	if p.Last == "" || q.Request || e.Now().Sub(p.LastAt) > config.Talk.Answer {
		return false
	}
	if e.wrongCode(p, q) {
		return true
	}
	if p.LastKind == "takeoff" && q.Intent == "takeoff" {
		return true // "cleared for takeoff" garbled by the recognition
	}
	if e.wordForWord(p, q) {
		return true
	}
	switch q.Intent {
	case "negative", "sayagain", "mayday", "pan", "minfuel", "unable", "goaround", "standby", "cancel", "abortapp", "radiocheck", "hello":
		return false
	}
	if q.Intent == "squawking" && p.XP.Wait {
		return false // carrying out the instruction
	}
	return e.saysNothingNew(p, q)
}

// wrongCode corrects a transponder code read back with a mistake.
func (e *Engine) wrongCode(p *model.Pilot, q *nlu.Parsed) bool {
	m := model.ReSaidCode.FindStringSubmatch(q.Norm)
	if m == nil || p.Code == "" || m[1] == p.Code || !strings.Contains(p.Last, "squawk "+p.Code) {
		return false
	}
	if e.Once(p, "code"+p.Code, config.Transponder.CorrectEvery) { // one correction is enough
		e.Say(p, "squawk", p.LastRwy, "negative, squawk %s", p.Code)
	}
	return true
}

// wordForWord: every useful word comes from the last instruction.
func (e *Engine) wordForWord(p *model.Pilot, q *nlu.Parsed) bool {
	if q.Intent == "mayday" || q.Intent == "minfuel" || reportable[q.Intent] && !strings.Contains(q.Norm, "report") {
		return false
	}
	words, same, _ := e.echoed(p, q.Norm)
	return words >= 4 && same == words
}

// echo counts the useful words of a message, as echoed gives them.
type echo struct{ words, same, other int }

// saysNothingNew: the words heard come from the last instruction, and do not make a report.
func (e *Engine) saysNothingNew(p *model.Pilot, q *nlu.Parsed) bool {
	heard := q.Norm
	if q.Repaired != "" { // compare what was said, not what was guessed
		var r nlu.Parsed
		heard = nlu.Normalize(p.Said, p.Accepted(), e.F, &r)
	}
	var n echo
	n.words, n.same, n.other = e.echoed(p, heard)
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
	case n.words == 0 || q.Intent == "freqq" || q.Intent == "transq":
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
