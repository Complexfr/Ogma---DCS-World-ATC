package atc

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// ---- Pilot messages --------------------------------------------------

func (e *Engine) Prior(p *model.Pilot) map[string]float64 {
	m := map[string]float64{}
	add := func(v float64, in ...string) {
		for _, x := range in {
			m[x] = v
		}
	}
	switch p.Phase {
	case model.PhNew, model.PhStart:
		add(0.05, "startup", "taxi")
	case model.PhTaxi, model.PhHold, model.PhLineup:
		add(0.05, "ready", "takeoff", "lineup")
	case model.PhTakeoff, model.PhDep:
		add(0.05, "takeoff", "airborne", "leave")
	case model.PhInbound, model.PhPattern, model.PhCleared:
		add(0.05, "downwind", "base", "final", "landing", "goaround")
	case model.PhRollout:
		add(0.08, "vacated", "taxiback")
	}
	// Sound distance tolerated depending on the phase ("~" keys): what is expected
	// gets through more easily, what would be absurd almost never does.
	near := func(in ...string) {
		for in := range phrase.RequestText {
			m["~"+in] = -0.5
		}
		for _, x := range []string{"negative", "sayagain"} {
			m["~"+x] = -0.4
		}
		for _, x := range in {
			m["~"+x] = 0.2
		}
	}
	switch p.Phase {
	case model.PhNew:
		near("startup", "taxi", "inbound", "radiocheck", "info", "crossing", "vectors")
	case model.PhStart:
		near("taxi", "startup", "ready", "radiocheck", "circuits")
	case model.PhTaxi, model.PhHold, model.PhLineup:
		near("ready", "takeoff", "lineup", "notready", "taxi")
	case model.PhTakeoff, model.PhDep:
		near("airborne", "leave", "circuits", "inbound")
	case model.PhInbound, model.PhPattern, model.PhCleared:
		near("downwind", "base", "final", "landing", "goaround", "abortapp", "sight", "nocontact", "overhead", "initial", "break", "vectors", "vacated")
	case model.PhRollout:
		near("vacated", "taxiback", "taxi")
	}
	if o := e.Track(p); o != nil {
		if o.Ground {
			add(-0.3, "goaround", "downwind", "base", "airborne")
			if p.Phase == model.PhNew {
				add(-0.1, "inbound")
			}
		} else {
			add(-0.25, "taxi", "startup", "taxiback", "vacated", "ready")
		}
	}
	return m
}

// Hear handles a pilot transmission, then has it graded.
func (e *Engine) Hear(p *model.Pilot, text string) nlu.Parsed {
	last, first := "", !p.Greeted && !p.Contacted || p.New
	if p.Due(e.Now()) {
		last = p.Last
	}
	q := nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)
	p.TalkAt, p.Said = e.Now(), text
	p.Hail = q.Svc
	g := p.Grade(text, q, last, first)
	for i := range g.Tips {
		if e.French {
			g.Tips[i] = french.FrTips.Replace(g.Tips[i])
		}
	}
	e.Grade(p, g)
	if e.Persona(p).Strict && slices.Contains(g.Keys, "mots") && e.Once(p, "strict", 4*time.Minute) {
		p.Pre = "use standard phraseology, "
	}
	return e.hear(p, text)
}

func (e *Engine) hear(p *model.Pilot, text string) nlu.Parsed {
	if s := e.InfoCheck(text); s != "" {
		p.Pre = s
		text = desk.ReWithInfo.ReplaceAllString(text, "")
		defer func() { p.Pre = "" }()
	}
	q := nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)
	if e.Ground.RunwayClear(p, q) {
		return q
	}
	if q.Station != nil && q.Station != e.F.Main() && e.Called(q.Station) {
		// The pilot calls another airfield: its runways and points change.
		e.SetField(q.Station)
		p = e.Pilot(p.ID, p.Callsign)
		q = nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)
	}
	if q.Callsign != "" {
		p.Callsign = q.Callsign // ATC answers with the callsign used
	}
	if s := e.F.StripOf(q.Runway); s != nil && e.F.Runway(q.Runway) == "" && (q.Request || p.Phase == model.PhNew || p.Phase == model.PhStart || p.Phase == model.PhInbound || p.Phase == model.PhLeft) {
		e.Strips.SetStrip(s)
	}
	if r := e.F.Runway(q.Runway); r != "" {
		q.Runway = r
	}
	if raw := e.Said; e.PresetTalk(p, q.Norm, text, raw) {
		p.Contacted = true
		return q
	}
	if p.Svc == station.Military {
		raw := text
		if e.Said != "" {
			raw = e.Said
		}
		if done, _ := e.Codes.AuthHear(p, station.Military, raw, q.Intent, func() { e.hear(p, text) }); done {
			p.Contacted = true
			return q
		}
	}
	if e.Caught(p, q.Norm) {
		return q
	}
	e.Objected(p, q.Intent)
	first := p.New
	p.New = false
	if first {
		q = e.checkin(p, q)
	}
	if p.Confirm != nil {
		c := *p.Confirm
		p.Confirm = nil
		yes := q.Intent == "affirm" || q.Intent == "ack" || q.Intent == c.Intent || len(strings.Fields(q.Norm)) < 5 && reYes.MatchString(q.Norm)
		if q.Intent == "sayagain" || !yes && q.Score < 0.55 && !q.Request && p.Misses < 2 && phrase.RequestText[c.Intent] != "" {
			p.Misses++
			p.Confirm = &c // question still pending
			e.Say(p, "", "", "confirm %s", phrase.RequestText[c.Intent])
			return q
		}
		if yes {
			w := nlu.LessonSure
			if q.Intent == "ack" || c.Guess {
				w = 1 // vague answer, or question asked based on the phase
			}
			e.Learn(p, c.Norm, c.Intent, w)
			p.Unclear = nil
			q = c
			if c.Guess {
				q.Norm = "" // the misheard words say nothing about the request
			}
			q.Score = 1
		} else if q.Intent == "negative" {
			if !c.Guess {
				e.Learn(p, c.Norm, c.Intent, -nlu.LessonSure)
			}
			e.Say(p, "", "", "roger, say your request")
			return q
		}
	}
	if p.LastKind == "clearance" && e.Now().Sub(p.LastAt) < time.Minute && e.Instruments.ClearanceReadback(p, &q) {
		return q
	}
	if e.Strips.Waits(p, q) {
		return q
	}
	if e.repeated(p, &q) {
		p.Misses, p.Contacted = 0, true
		return q // readback: nothing to answer
	}
	if m := reFlight.FindStringSubmatch(q.Norm); m != nil {
		fmt.Sscan(m[1]+m[2], &p.Flight)
		p.Split = false
	}
	if q.Score < 0.55 && reOnlyRwy.MatchString(q.Norm) && p.LastRwy != "" && e.Now().Sub(p.LastAt) < 40*time.Second {
		q.Intent, q.Score = "ack", 1
	}
	if p.LastKind == "contact" && e.Now().Sub(p.LastAt) < 25*time.Second && !q.Request && (q.Score < 0.55 || q.Intent == "leave" || q.Intent == "ack" || q.Intent == "position") {
		return q // readback of the frequency change
	}
	if q.Score < 0.55 && !q.Request && e.Now().Sub(p.LastAt) < 30*time.Second && echoes(q.Norm, p.Last) {
		return q // readback reduced to the numbers: heading, altitude, runway
	}
	if q.Score < 0.55 && p.IFR.Talk {
		return q // vectoring in progress: do not cut it off
	}
	if q.Score < 0.55 {
		p.Misses++
		e.Miss(p, text, q.Norm)
		e.NotGot(p, q.Norm)
		ask, guess := e.question(p, q)
		switch {
		case p.XP.Wait && e.Now().Sub(p.LastAt) < 30*time.Second:
			e.Say(p, "squawk", "", "say again, squawk %s ident", p.Code)
			return q
		case p.LastKind != "" && e.Now().Sub(p.LastAt) < 20*time.Second && q.Norm == "":
			return q // callsign alone after a clearance: acknowledgement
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
		return q
	}
	if q.Score < nlu.SureScore && phrase.RequestText[q.Intent] != "" {
		e.Miss(p, text, q.Norm)
		c := q
		p.Confirm = &c
		e.Say(p, "", "", "confirm %s", phrase.RequestText[q.Intent])
		return q
	}
	p.Misses = 0
	p.Contacted = true
	if q.Learned {
		p.Taught = nlu.Taught{Norm: q.Norm, In: q.Intent, At: e.Now()}
	} else if q.Intent != "hello" && q.Intent != "ack" {
		e.Understood(p, q.Intent)
	}
	if e.readback(p, &q) {
		return q
	}
	if p.Svc == station.Tower && p.From == station.Approach && (q.Intent == "vectors" || q.Intent == "ifr" || q.Intent == "hello" || q.Intent == "inbound" && p.Phase == model.PhPattern || q.Intent == "landing" && p.Phase == model.PhPattern) {
		e.Vectors.Arrival(p, q) // tower takes over, without sending back to approach
		return q
	}
	if q.Intent == "noxp" {
		e.Transponder.ModeOut(p, q)
		return q
	}
	if q.Intent == "squawking" {
		e.squawking(p, q)
		return q
	}
	if _, rule := model.RegimeOf(q.Norm); station.EnRoute(p.Svc) && rule != "" && (q.Intent == "hello" || q.Intent == "ifr" && rule == "V" || q.Intent == "") {
		q.Intent, q.Score = "regime", 1 // "Rostov Control, Colt 1-1, VFR"
	}
	if e.Regimes.Identify(p, q) {
		return q
	}
	e.route(p, q)
	p.Pre = ""
	return q
}

// route hands an understood request to the position that handles it.
func (e *Engine) route(p *model.Pilot, q nlu.Parsed) {
	if station.EnRoute(p.Svc) && e.Regimes.Enroute(p, q) {
		return
	}
	if svc := e.Need(p, q); !station.EnRoute(p.Svc) && e.Wrong(p, svc) {
		w := q
		w.Station, w.Svc = nil, ""
		p.Want = &w
		return
	}
	e.act(p, q)
}

// checkin completes a first message on a new position: the request made to the
// previous position follows the pilot.
func (e *Engine) checkin(p *model.Pilot, q nlu.Parsed) nlu.Parsed {
	w := p.Want
	p.Want = nil
	bare := q.Score < 0.55 && len(strings.Fields(q.Norm)) < 4 || q.Intent == "hello" || q.Intent == "ack" ||
		q.Intent == "leave" && !strings.Contains(q.Norm, "leav") && !strings.Contains(q.Norm, "change")
	if !bare && !(w != nil && w.Intent == "vectors" && (q.Intent == "inbound" || q.Intent == "landing")) {
		return q
	}
	o := e.Track(p)
	switch {
	case w != nil:
		w.Callsign, w.Request = q.Callsign, true
		return *w
	case p.Svc == station.Ground && p.From == station.Tower && p.Phase == model.PhRollout && o != nil && !o.OnRunway(e.F):
		q.Intent = "vacated"
	default:
		q.Intent = "hello"
	}
	q.Score = 1
	return q
}

var reDigits = phrase.RegexpMust(`\d+`)

// echoes says whether a message contains only numbers from the last instruction.
func echoes(said, last string) bool {
	l := reDigits.FindAllString(said, -1)
	all := strings.Join(reDigits.FindAllString(last, -1), " ")
	n := 0
	for _, x := range l {
		// "265 3 thousand" sometimes comes out joined: "2653 thousand".
		ok := strings.Contains(" "+all, " "+x)
		for i := 2; i < len(x) && !ok; i++ {
			ok = strings.Contains(" "+all+" ", " "+x[:i]+" ") && strings.Contains(" "+all, " "+x[i:])
		}
		if !ok {
			return false
		}
		n += len(x)
	}
	return n >= 2
}

// A misheard callsign sticks its digits to the number: "one one, three ships"
// gives "113 ships".
var reFlight = phrase.RegexpMust(`\bflight of (\d)\b|\b\d{0,3}([1-9]) ships?\b`)

// reLater: the pilot repeats what they will do later, "will contact tower when
// ready". It is neither a request nor a report.
var reLater = phrase.RegexpMust(`\bwhen (?:i am |i m |im )?ready\b|\breport ready\b|\b(?:will|wilco|shall|going to|ll)\b.{0,40}\b(?:report|call|contact|advise|switch|monitor)\b|\bcontact(?:ing)? (?:\w+ ){0,2}(?:tower|ground|approach|control|radar|center|military)\b`)

var reLaterAsk = phrase.RegexpMust(`\b(?:report|call|contact|push|say when)\b`)

var reFiller = phrase.RegexpMust(`\b(?:roger|wilco|copy|copied|will|to|and|the|a|on|at|for|of|is|you|i|we|uh|um|okay|ok|be|in|with|when|then|tower|ground|approach|control|radar|center|military|runway|point)\b`)

// echoed counts the pilot's useful words and those that come from the last
// instruction; other counts those that come from a part other than "report ...".
func (e *Engine) echoed(p *model.Pilot, said string) (words, same, other int) {
	var q nlu.Parsed
	last := " " + nlu.Normalize(p.Last, "", e.F, &q) + " "
	rest := ""
	for _, x := range strings.Split(p.Last, ", ") {
		if !desk.ReTold.MatchString(x) {
			var r nlu.Parsed
			rest += " " + nlu.Normalize(x, "", e.F, &r) + " "
		}
	}
	name := " " + nlu.Joined(e.F.Name) + " " + nlu.PlainText(p.Callsign) + " "
	for _, w := range strings.Fields(reFiller.ReplaceAllString(said, " ")) {
		if strings.Contains(name, " "+w+" ") || w == p.Rwy || w == p.LastRwy {
			continue // said in every message
		}
		words++
		if strings.Contains(last, " "+w+" ") {
			same++
			if strings.Contains(rest, " "+w+" ") {
				other++
			}
		}
	}
	return
}

var reThanks = phrase.RegexpMust(`\bthank`)

var reYes = phrase.RegexpMust(`\b(?:affirm\w*|confirm\w*|agreed?|yes|yeah|yep|correct|that is right|roger)\b`)

// repeated recognises a readback with nothing to correct or add, even when speech
// recognition has garbled part of it.
func (e *Engine) repeated(p *model.Pilot, q *nlu.Parsed) bool {
	if p.Last == "" || q.Request || e.Now().Sub(p.LastAt) > 40*time.Second {
		return false
	}
	if m := model.ReSaidCode.FindStringSubmatch(q.Norm); m != nil && p.Code != "" && m[1] != p.Code && strings.Contains(p.Last, "squawk "+p.Code) {
		if e.Once(p, "code"+p.Code, time.Hour) { // one correction is enough
			e.Say(p, "squawk", p.LastRwy, "negative, squawk %s", p.Code)
		}
		return true
	}
	if p.LastKind == "takeoff" && q.Intent == "takeoff" {
		return true // "cleared for takeoff" garbled by the recognition
	}
	if q.Intent != "mayday" && q.Intent != "minfuel" && (!reportable[q.Intent] || strings.Contains(q.Norm, "report")) {
		if words, same, _ := e.echoed(p, q.Norm); words >= 4 && same == words {
			return true // word for word
		}
	}
	switch q.Intent {
	case "negative", "sayagain", "mayday", "pan", "minfuel", "unable", "goaround", "standby", "cancel", "abortapp", "radiocheck", "hello":
		return false
	}
	if q.Intent == "squawking" && p.XP.Wait {
		return false // carrying out the instruction
	}
	heard := q.Norm
	if q.Repaired != "" { // compare what was said, not what was guessed
		var r nlu.Parsed
		heard = nlu.Normalize(p.Said, p.Accepted(), e.F, &r)
	}
	words, same, other := e.echoed(p, heard)
	if q.Intent == "" && reThanks.MatchString(q.Norm) && words < 3 {
		return true
	}
	if q.Runway != "" && strings.Contains(q.Norm, "runway") && p.LastRwy != "" && q.Runway != p.LastRwy {
		return false // wrong runway: to be corrected
	}
	if other >= 3 && same*10 >= words*9 {
		return true // the whole instruction, word for word
	}
	if e.Truly(p, q) {
		return false // they really are there: it is a report
	}
	if reLater.MatchString(q.Norm) && reLaterAsk.MatchString(p.Last) {
		return true
	}
	if desk.ReTold.MatchString(q.Norm) && desk.ReTold.MatchString(p.Last) {
		return true // "will report operations complete"
	}
	switch {
	case words == 0 || q.Intent == "freqq" || q.Intent == "transq":
		return false
	case q.Score < 0.55:
		return same >= 3 || same == words && words > 1
	case q.Score < nlu.SureScore:
		return same >= 2 && same*4 >= words*3
	case q.Intent == "opsdone" || reportable[q.Intent]:
		return other >= 1 && same*4 >= words*3 // they also repeat the rest of the instruction
	}
	return other >= 2 && same*4 >= words*3
}

var reNowReady = phrase.RegexpMust(`\b(?:ready|lined up|takeoff)\b`)

// question picks, when the phrase stays unclear, the shortest question that
// unblocks the situation, instead of asking to repeat everything. guess is the
// request retained if the pilot answers "affirm".
func (e *Engine) question(p *model.Pilot, q nlu.Parsed) (ask, guess string) {
	heard := q.Request || q.Callsign != "" || q.Station != nil || q.Svc != ""
	if !heard && p.Misses < 2 {
		return "", "" // nothing recognisable: plain say again
	}
	o := e.Track(p)
	switch {
	case o == nil:
	case p.Phase == model.PhRollout && !o.OnRunway(e.F):
		return "confirm runway vacated", "vacated"
	case p.Phase == model.PhHold:
		return strings.Replace(e.ReadyCall(p), "report", "confirm", 1), "ready"
	case p.Phase == model.PhNew && o.Ground, p.Phase == model.PhStart:
		return "say your request, start-up or taxi", ""
	case p.Phase == model.PhTaxi:
		return e.ReadyCall(p), ""
	case p.Phase == model.PhInbound, p.Phase == model.PhPattern:
		return "say your position", ""
	case !o.Ground && p.Phase == model.PhNew:
		return "say your position and intentions", ""
	case !o.Ground && p.Phase == model.PhDep:
		return "say your intentions", ""
	}
	return "", ""
}
