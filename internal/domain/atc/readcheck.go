package atc

import (
	"regexp"
	"slices"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// The controller compares each value read back with the one given, and says the wrong ones again
// until they are right. A value left out, or too garbled to be a value, is not a mistake.

// item is a value to read back.
type item struct {
	kind  string
	value string // as compared
	say   string // as the controller says it again
}

var (
	// Only instructions: "Batumi airfield heading 085, 16 miles" and "highest ground 6200 feet" are information.
	reTellHeading = regexp.MustCompile(`(?:turn (left|right)(?: immediately)?|(?:turn|leave) immediately|fly|continue) heading (\d{3})|heading (\d{3}) approved`)
	reTellLevel   = regexp.MustCompile(`(?:\b(?:climb and maintain|descend and maintain|continue descent|climb|descend|maintain)|(?:^|, )altitude) (?:flight level (\d{3})|(\d{3,5}) feet)`)
	reTellCeiling = regexp.MustCompile(`maximum flight level (\d{3})|(\d{3,5}) feet or below`)
	reTellPress   = regexp.MustCompile(`(?:QNH|QFE|altimeter) ([\d.]+\d)|(\d{3}) millimeters`)
	reTellFreq    = regexp.MustCompile(`contact (.+?) on (\d{3}\.\d+)`)
	reTellChannel = regexp.MustCompile(`push channel (\d+)`)
	reTellCode    = regexp.MustCompile(`squawk ([0-7]{4})`)
	reTellPoint   = regexp.MustCompile(`holding point (\w+)`)

	reBackHeading = phrase.RegexpMust(`\b(?:heading|left|right) (?:to )?(\d{3})\b`)
	reBackTurn    = phrase.RegexpMust(`\b(left|right) (?:turn )?(?:to )?(?:heading )?(?:to )?\d{3}\b`)
	reBackLevel   = phrase.RegexpMust(`\b(?:flight )?level (\d{2,3})\b|\b(\d{3,5}) feet\b|\b(?:climb|descend|maintain|altitude|down to|up to) (?:to |and maintain )?(\d{4,5})\b`)
	reBackCeiling = phrase.RegexpMust(`\b(?:maximum|not above) (?:altitude )?(?:flight )?(?:level )?(\d{2,5})\b|\b(\d{2,5})(?: feet)? or (?:below|less)\b`)
	reBackPress   = phrase.RegexpMust(`\baltimeter (?:is )?(\d{2}\.\d{2}|\d{3,4})\b`)
	reBackFreq    = phrase.RegexpMust(`\b([1-3]\d{2}\.\d{1,3})\b`)
	reBackChannel = phrase.RegexpMust(`\bchannel (\d{1,2})\b`)
	reBackPoint   = phrase.RegexpMust(`\bhold(?:ing)? (?:short )?(?:point |at )(alpha|bravo|charlie|delta|echo|foxtrot|golf|hotel|india|juliet|kilo|lima|mike|november|oscar|papa|quebec|romeo|sierra|tango|uniform|victor|whiskey|xray|yankee|zulu)\b`)

	// Where the aircraft is, not what it was told to do.
	reBackNow = phrase.RegexpMust(`\b(?:passing|leaving|through|currently|present|out of|level at|presently|with you|in sight|\d+ miles|point_\w+)\b`)
)

// plainNumber compares "132.0" and "132", "030" and "30".
func plainNumber(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return strings.TrimLeft(strings.ReplaceAll(s, ".", ""), "0")
}

// toldItems lists the values of a message of the controller.
func toldItems(told string) (l []item) {
	for _, m := range reTellHeading.FindAllStringSubmatch(told, -1) {
		l = append(l, item{"heading", plainNumber(m[2] + m[3]), m[0]})
		if m[1] != "" {
			l = append(l, item{"turn", m[1], m[0]})
		}
	}
	for _, m := range reTellLevel.FindAllStringSubmatch(told, -1) {
		l = append(l, item{"level", plainNumber(m[1]) + plainNumber(m[2]), strings.TrimPrefix(m[0], ", ")})
	}
	for _, m := range reTellCeiling.FindAllStringSubmatch(told, -1) {
		l = append(l, item{"ceiling", plainNumber(m[1]) + plainNumber(m[2]), m[0]})
	}
	for _, m := range reTellPress.FindAllStringSubmatch(told, -1) {
		l = append(l, item{"pressure", plainNumber(m[1] + m[2]), m[0]})
	}
	for _, m := range reTellFreq.FindAllStringSubmatch(told, -1) {
		l = append(l, item{"frequency", plainNumber(m[2]), m[0]})
	}
	for _, m := range reTellChannel.FindAllStringSubmatch(told, -1) {
		l = append(l, item{"channel", plainNumber(m[1]), m[0]})
	}
	for _, m := range reTellCode.FindAllStringSubmatch(told, -1) {
		l = append(l, item{"code", m[1], m[0]})
	}
	for _, m := range reTellPoint.FindAllStringSubmatch(told, -1) {
		l = append(l, item{"point", strings.ToLower(m[1]), m[0]})
	}
	return
}

// backValues lists what the pilot says for each kind of value.
func (e *Engine) backValues(p *model.Pilot, told, norm string) map[string][]string {
	n := plainest(nlu.Corrected(norm))
	v := map[string][]string{}
	add := func(kind string, re *regexp.Regexp, s string) {
		for _, m := range re.FindAllStringSubmatch(s, -1) {
			x := strings.Join(m[1:], "")
			if kind != "turn" && kind != "point" {
				x = plainNumber(x)
			}
			v[kind] = append(v[kind], x)
		}
	}
	add("heading", reBackHeading, n)
	add("turn", reBackTurn, n)
	if !reBackNow.MatchString(n) {
		add("level", reBackLevel, reBackCeiling.ReplaceAllString(n, ""))
	}
	add("ceiling", reBackCeiling, n) // below it, the pilot chooses the altitude
	add("pressure", reBackPress, n)
	add("frequency", reBackFreq, n)
	add("channel", reBackChannel, n)
	add("point", reBackPoint, n)
	if c := otherCode(p, told, n); c != "" {
		v["code"] = []string{c}
	}
	return v
}

// wrongItems gives the values of the instruction that were read back wrong.
func (e *Engine) wrongItems(p *model.Pilot, told, norm string) (wrong []item) {
	said := e.backValues(p, told, norm)
	items := toldItems(told)
	for i, x := range items {
		if slices.ContainsFunc(items[:i], func(y item) bool { return y.kind == x.kind }) {
			continue // one value of each kind is corrected
		}
		given := said[x.kind]
		if len(given) == 0 || slices.ContainsFunc(items, func(y item) bool { return y.kind == x.kind && slices.Contains(given, y.value) }) {
			continue
		}
		if x.kind == "turn" && slices.ContainsFunc(wrong, func(y item) bool { return y.say == x.say }) {
			continue // the heading is already said again
		}
		wrong = append(wrong, nearest(items, x, given[0]))
	}
	return
}

// nearest is the value the pilot most likely meant, among those of the same kind: "QNH 1013" is
// corrected with the QNH, not with the altimeter in inches. Otherwise x, the first one.
func nearest(items []item, x item, given string) item {
	best := len(given)
	for _, y := range items {
		if y.kind == x.kind && len(y.value) == len(given) && digitsOff(y.value, given) < best {
			x, best = y, digitsOff(y.value, given)
		}
	}
	return x
}

// Clearances that must not be confused: what was said, and what the pilot believes.
var misreads = []struct {
	told string
	back *regexp.Regexp
}{
	{"line up and wait", phrase.RegexpMust(`\bcleared (?:for )?(?:immediate )?takeoff\b`)},
	{"hold short", phrase.RegexpMust(`\bcleared (?:for )?(?:immediate )?takeoff\b|\blineup\b|\bcross(?:ing)? runway\b`)},
	{"hold position", phrase.RegexpMust(`\bcleared (?:for )?(?:immediate )?takeoff\b|\blineup\b|\bcross(?:ing)? runway\b`)},
	{"continue approach", phrase.RegexpMust(`\bcleared (?:to )?land\b|\bcleared (?:for )?(?:the )?(?:touchandgo|option|lowpass)\b`)},
}

// misread is the clearance to say again when the pilot reads back another one.
func misread(told, norm string) string {
	if strings.Contains(told, "cleared ") {
		return ""
	}
	norm = strings.ReplaceAll(norm, "ready for lineup", "") // "report ready for line-up"
	for _, x := range misreads {
		if !x.back.MatchString(norm) {
			continue
		}
		for _, part := range strings.Split(told, ", ") {
			if strings.Contains(part, x.told) {
				return part
			}
		}
	}
	return ""
}

// checkBack corrects a readback with a wrong value, until it is right. True if the message is handled.
func (e *Engine) checkBack(p *model.Pilot, q *nlu.Parsed) bool {
	told, kind, rwy, fixing := p.Last, p.LastKind, p.LastRwy, e.fixing(p)
	if fixing {
		told, kind, rwy = p.Wrong.Told, p.Wrong.Kind, p.Wrong.Rwy
	}
	if !fixing && e.Now().Sub(p.LastAt) > config.Talk.Answer || e.newSubject(p, q) {
		p.Wrong = nil
		return false
	}
	if q.Runway != "" && rwy != "" && q.Runway != rwy {
		return false // the whole instruction is said again
	}
	norm := e.heard(p, q)
	wrong := e.corrections(p, told, norm)
	switch {
	case wrong != "":
		p.Wrong = &model.Correction{Told: told, Kind: kind, Rwy: rwy, Say: wrong}
		e.Say(p, kind, rwy, "negative, %s", p.Wrong.Say)
		p.Wrong.Reply = p.Last
		return true
	case !fixing:
		return false
	case !e.givesBack(p, norm):
		if q.Intent != "ack" && q.Intent != "affirm" && q.Score >= config.Hearing.Heard {
			return false // something else: the correction still waits
		}
		e.sayAgainFix(p)
		return true
	}
	p.Wrong, p.Misses, p.Contacted = nil, 0, true
	if kind == "clearance" {
		e.Say(p, "", "", "readback correct, report ready for start-up")
	}
	return true
}

// corrections gives what to say again, empty if nothing is wrong.
func (e *Engine) corrections(p *model.Pilot, told, norm string) string {
	var say []string
	for _, x := range e.wrongItems(p, told, norm) {
		say = append(say, x.say)
	}
	if s := misread(told, norm); s != "" {
		say = append(say, s)
	}
	return strings.Join(say, ", ")
}

// fixing tells whether a correction still waits for the right value, on the same position.
func (e *Engine) fixing(p *model.Pilot) bool {
	return p.Wrong != nil && e.Now().Sub(p.LastAt) < config.Talk.Answer && p.Last == p.Wrong.Reply
}

// newSubject: a request, a question or an emergency, not a readback.
func (e *Engine) newSubject(p *model.Pilot, q *nlu.Parsed) bool {
	return p.Last == "" || e.asks(p, q) || e.Truly(p, q) || reUnable.MatchString(q.Norm) ||
		oneOf(q.Intent, "negative", "sayagain", "mayday", "pan", "minfuel", "unable", "goaround", "cancel", "abortapp", "radiocheck", "standby", "codeq", "freqq", "transq", "altq", "fault", "souls",
			"emdescent", "deviate", "clearedq", "hung", "bird", "divert")
}

var reUnable = phrase.RegexpMust(`\bunable\b`) // "unable, maintaining 4000 feet" is heard as an altitude

// givesBack tells whether the pilot has said the values that were corrected. They are right, since
// none is wrong.
func (e *Engine) givesBack(p *model.Pilot, norm string) bool {
	said := e.backValues(p, p.Wrong.Told, norm)
	n := " " + plainest(norm) + " "
	if norm == "" { // a letter alone, "Alpha", is not kept in the message understood
		n = strings.ReplaceAll(nlu.PlainText(p.Said), nlu.PlainText(p.Callsign), "")
	}
	for _, x := range toldItems(p.Wrong.Say) {
		if x.kind != "turn" && len(said[x.kind]) == 0 && !slices.ContainsFunc(strings.Fields(n), func(w string) bool { return plainNumber(w) == x.value }) {
			return false
		}
	}
	if !valueless(p.Wrong.Say) {
		return true
	}
	words, same, _ := e.echoed(p, p.Wrong.Say, norm)
	return words > 0 && same*2 >= words // a clearance, without a value
}

// sayAgainFix says the corrected values again.
func (e *Engine) sayAgainFix(p *model.Pilot) {
	e.Say(p, p.Wrong.Kind, p.Wrong.Rwy, "I say again, %s, read back", p.Wrong.Say)
	p.Wrong.Reply = p.Last
}

// fixTick says the correction again to a pilot who does not answer, a few times.
func (e *Engine) fixTick(p *model.Pilot) {
	if p.Wrong == nil {
		return
	}
	if !e.fixing(p) {
		p.Wrong = nil
		return
	}
	if p.TalkAt.After(p.LastAt) || e.Now().Sub(p.LastAt) < config.Talk.FixEvery || p.Wrong.Again >= config.Talk.FixTimes {
		return
	}
	p.Wrong.Again++
	e.sayAgainFix(p)
}

// valueless: no value to compare in this text.
func valueless(s string) bool { return len(toldItems(s)) == 0 }
