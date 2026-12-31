package atc

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

func New(f *geo.Airfield) *Engine {
	return wire(&desk.State{F: f, Air: &desk.AirReports{}, Tr: traffic.New(f), Pilots: map[string]*model.Pilot{}, Side: map[string]*model.Pilot{},
		Ports: desk.Ports{Now: time.Now, Out: func(*model.Pilot, string) {}, Miss: func(*model.Pilot, string, string) {}, Grade: func(*model.Pilot, model.Grade) {}}})
}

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

// reportable: what ATC asks to be reported.
var reportable = map[string]bool{"ready": true, "vacated": true, "airborne": true, "downwind": true, "base": true, "final": true, "initial": true, "position": true, "highkey": true, "lowkey": true, "leave": true, "sight": true, "dearmed": true}

// readback checks the readback. True if the message is fully handled.
func (e *Engine) readback(p *model.Pilot, q *nlu.Parsed) bool {
	fresh := e.Now().Sub(p.LastAt) < 40*time.Second && p.LastKind != ""
	if fresh && !q.Request && e.Ground.AlsoRunway(p.Last, q.Runway, p.LastRwy) {
		q.Runway = p.LastRwy // they read back the runway to hold short of
	}
	valid := q.Runway == e.F.RwyA || q.Runway == e.F.RwyB || fresh && q.Runway == p.LastRwy
	if q.Runway != "" && !valid {
		if fresh && p.LastRwy != "" {
			e.Say(p, p.LastKind, p.LastRwy, "negative, runway %s, I say again, %s", p.LastRwy, model.StripAgain(p.Last))
		} else {
			arr, dep := e.Runways()
			if o := e.Track(p); o != nil && o.Ground {
				arr = dep
			}
			if e.F.StripOf(q.Runway) != nil {
				e.Say(p, "", "", "negative, your runway is %s, request runway %s if required", p.Rwy, q.Runway)
				return true
			}
			e.Say(p, "", "", "there is no runway %s at %s, runway in use is %s", q.Runway, e.F.Name, arr)
		}
		return true
	}
	if !fresh {
		return false
	}
	if q.Runway != "" && p.LastRwy != "" && q.Runway != p.LastRwy && !q.Request {
		e.Say(p, p.LastKind, p.LastRwy, "negative, runway %s, I say again, %s", p.LastRwy, model.StripAgain(p.Last))
		return true
	}
	o := e.Track(p)
	leg := ""
	if o != nil && p.Rwy != "" {
		leg, _ = o.Leg(e.F, p.Rwy)
	}
	is := func(l ...string) bool {
		for _, x := range l {
			if q.Intent == x {
				return true
			}
		}
		return false
	}
	if q.Runway != "" && q.Runway == p.LastRwy && reOnlyRwy.MatchString(q.Norm) {
		return true // runway alone, correctly read back
	}
	echo := e.Now().Sub(p.LastAt) < 40*time.Second && !q.Request
	if q.Point != "" && q.Point == p.Via && o != nil && o.Pos.Sub(e.F.Point(p.Via).Pos).Len() < 3.5*geo.Nm && !desk.ReWill.MatchString(q.Norm) {
		return false // real report, even right after the instruction
	}
	if echo && is("altimeter", "wind") {
		return true // pressure or wind repeated with the instruction
	}
	if echo && q.Intent == "local" && q.Local != "" && (p.LastKind == "local" || p.LastKind == "join" || p.LastKind == "taxi") {
		return true // instructions repeated
	}
	switch p.LastKind {
	case "regime":
		if echo && (q.Intent == "regime" || q.Intent == "ifr" || q.Intent == "level" || q.Intent == "squawking" && strings.Contains(q.Norm, p.Code)) {
			return true
		}
	case "startup":
		if echo && is("startup", "altimeter", "wind") {
			return true
		}
	case "taxi":
		atHold := o != nil && o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() < 120
		if echo && is("taxi", "taxiback", "altimeter", "crossrwy") || echo && is("squawking") && strings.Contains(q.Norm, p.Code) || echo && is("ready", "position") && !strings.Contains(q.Norm, "ready") && !atHold {
			return true // correct: the controller stays silent
		}
	case "hold":
		if echo && is("ready", "ack") && !strings.Contains(q.Norm, "ready") {
			return true
		}
	case "lineup":
		if echo && is("lineup") {
			return true
		}
	case "takeoff":
		// "Taking off", "rolling", "cleared for takeoff": same meaning after the clearance.
		if is("takeoff", "ready", "lineup") && !q.Request {
			return true
		}
	case "join":
		if echo && (e.Now().Sub(p.LastAt) < 25*time.Second && is("inbound", "landing", "overhead", "position") || is("downwind", "base", "final", "initial") && o != nil && leg != q.Intent && q.Intent != "initial") {
			return true
		}
		if echo && is("downwind", "base", "final", "initial") && desk.ReWill.MatchString(q.Norm) {
			return true
		}
	case "land":
		if echo && is("landing", "final", "inbound") {
			return true
		}
	case "goaround":
		if q.Intent == "goaround" || echo && is("downwind", "position", "ack") && leg != "downwind" {
			return true
		}
	case "vector":
		if echo && is("vectors", "heading", "final") {
			return true
		}
	}
	return false
}

var reOnlyRwy = phrase.RegexpMust(`^runway \d+$`)

func (e *Engine) act(p *model.Pilot, q nlu.Parsed) {
	e.MarkDid(q.Intent)
	o := e.Track(p)
	ground := o != nil && o.Ground
	air := o != nil && !o.Ground
	if ground && e.F.Point(q.Point) != nil {
		p.Exit = q.Point
	}
	if q.Kind != "" && q.Intent != "takeoff" {
		p.Kind = q.Kind
	}
	// On the ground, "when airborne, request to re-enter the pattern" asks for traffic patterns.
	if ground && nlu.ReRePattern.MatchString(q.Norm) && (q.Intent == "inbound" || q.Intent == "airborne") {
		q.Intent = "circuits"
	}
	if q.Intent == "mayday" || q.Intent == "pan" || q.Intent == "minfuel" {
		e.Surprises.Urgent(p)
	}
	if e.Strips.Closed(p, q, o) || e.Vectors.Local(p, q, o) || e.plainTalk(p, q, o) {
		return
	}
	if e.procs(p, q, o) {
		return
	}
	switch q.Intent {
	case "flightplan":
		e.Plans.PlanAsk(p, q)
	case "transq":
		e.SaysTL(p)
	case "slotq":
		e.Slotter.SlotAsk(p, q)
	case "freqq":
		e.FreqAsk(p, q)
	case "radiocheck":
		e.Say(p, "", "", "%s", e.Readability(p))
	case "hello":
		if p.Phase == model.PhRollout && o != nil && o.OnRunway(e.F) {
			e.Say(p, "", "", "report runway vacated") // called too early, still on the runway
			return
		}
		if air && p.IFR.On && (p.Phase == model.PhTakeoff || p.Phase == model.PhDep) {
			e.Instruments.IfrDepart(p, o)
			return
		}
		if air && p.IFR.On && p.IFR.Dest == e.F.Main() && p.IFR.App == "" {
			e.Instruments.WantIFR(p, nlu.Parsed{Intent: "ifr"})
			return
		}
		if !p.Greeted && e.Persona(p).Hello != "" {
			e.Say(p, "", "", "pass your message") // already greeted
			return
		}
		e.Say(p, "", "", "good day, pass your message")
	case "sayagain":
		if p.Last == "" {
			e.Say(p, "", "", "pass your message")
		} else {
			e.Say(p, p.LastKind, p.LastRwy, "I say again, %s", model.StripAgain(p.Last))
		}
	case "startup":
		e.PickDep(p, q)
		e.Plans.PlanGreet(p)
		p.Phase = model.PhStart
		e.Say(p, "startup", p.Rwy, "start-up approved, runway in use %s, %s%s%sreport ready to taxi", p.Rwy, e.WindText(), e.QnhText(), e.Slotter.DepSlot(p, 10*time.Minute))
	case "taxi":
		if air {
			e.Say(p, "", "", "you appear to be airborne, say your intentions")
			return
		}
		if p.Phase == model.PhRollout {
			e.Vectors.TaxiBack(p)
			return
		}
		e.Ground.Taxi(p, q)
	case "taxiback":
		e.Vectors.TaxiBack(p)
	case "notready", "standby":
		if p.Pending == "takeoff" || p.Phase == model.PhLineup || p.Phase == model.PhHold {
			p.Pending = ""
			e.Say(p, "hold", "", "roger, hold position, report ready")
		} else {
			e.Say(p, "", "", "roger, standing by")
		}
	case "lineup", "ready", "takeoff":
		if ground && e.Ground.StillCrossing(p) {
			return
		}
		e.Ground.WantTakeoff(p, q)
	case "cancel":
		p.Pending = ""
		if air {
			e.Say(p, "", "", "roger, say your intentions")
			return
		}
		p.Phase = model.PhHold
		if o != nil && o.OnRunway(e.F) {
			e.Say(p, "", "", "roger, takeoff cancelled, vacate the runway when able and report vacated")
			p.Phase = model.PhRollout
		} else {
			e.Say(p, "hold", e.Dep(p), "roger, takeoff cancelled, hold short runway %s", e.Dep(p))
		}
	case "airborne":
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return
		}
		p.Phase = model.PhDep
		if p.IFR.On && o != nil {
			if p.Svc == station.Tower {
				e.Say(p, "contact", "", "%s", e.Handoff(p, station.Approach, ""))
			} else {
				e.Instruments.IfrDepart(p, o)
			}
			return
		}
		if p.Circuits {
			p.Phase = model.PhPattern
			e.Say(p, "join", p.Rwy, "roger, %s-hand circuit runway %s, report downwind", geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
		} else {
			e.Say(p, "", "", "roger, resume own navigation, report leaving the frequency")
		}
	case "altq":
		if pt := e.F.Point(q.Point); pt != nil {
			e.Say(p, "", "", "point %s, %d feet or below", pt.Name, e.F.MaxFt)
			return
		}
		e.Say(p, "", "", "control zone %d feet or below, circuit altitude %d feet", e.F.MaxFt, e.F.CircuitFt)
	case "shutdown":
		if !ground {
			e.Say(p, "", "", "you appear to be airborne, say your intentions")
			return
		}
		p.Phase, p.Pending = model.PhNew, ""
		e.Say(p, "", "", "roger, shutdown approved, good day")
	case "climb":
		if ground {
			if p.Phase == model.PhLineup || reNowReady.MatchString(q.Norm) && p.Phase != model.PhTakeoff { // "ready, request unrestricted climb"
				p.Pre += "unrestricted climb approved, "
				e.Ground.WantTakeoff(p, q)
				p.Pre = ""
				return
			}
			e.Say(p, "", "", "unrestricted climb approved after departure")
			return
		}
		p.Phase = model.PhDep
		e.Say(p, "", "", "unrestricted climb approved, remain V F R, report leaving the frequency%s", e.TrafficTail(p))
	case "circuits":
		p.Circuits, p.Kind = true, "tg"
		if ground && p.Phase == model.PhTakeoff { // already cleared for takeoff
			e.Say(p, "", "", "closed traffic approved, report downwind")
			return
		}
		if ground && p.Rwy != "" && (o.OnRunway(e.F) || o.Pos.Sub(e.HoldPos(p, p.Rwy)).Len() < 120) && q.Runway == "" {
			p.Phase = model.PhHold // already at the holding point: do not make them taxi again
			e.Say(p, "", "", "closed traffic approved, %s", e.ReadyCall(p))
			return
		}
		if ground || o == nil && (p.Phase == model.PhNew || p.Phase == model.PhStart || p.Phase == model.PhTaxi) {
			if p.Phase == model.PhTaxi || p.Phase == model.PhHold {
				e.PickDep(p, q)
				e.Say(p, "taxi", p.Rwy, "circuits approved, taxi to %s, %s%s", e.Ground.TaxiRoute(p), e.Transponder.GroundCode(p), e.Handoff(p, station.Tower, e.ReadyCall(p))+e.Runway.WhenReady(p))
			} else {
				e.Ground.Taxi(p, q)
			}
			return
		}
		e.Vectors.Inbound(p, q)
	case "inbound", "crossing", "position":
		if q.Intent == "crossing" {
			if air || o == nil {
				p.Phase = model.PhDep
				e.Say(p, "", "", "transit approved, %d feet or below, %sreport leaving the control zone%s", e.F.MaxFt, e.QnhText(), e.TrafficTail(p))
				return
			}
			e.Say(p, "hold", "", "hold position, say your intentions")
			return
		}
		if pt := e.F.Point(q.Point); pt != nil && q.Intent == "position" && (p.Phase == model.PhDep || p.Phase == model.PhTakeoff || p.Phase == model.PhLeft) {
			if o != nil && o.Pos.Sub(pt.Pos).Len() > 3*geo.Nm {
				e.Say(p, "", "", "roger, %s", e.ToPoint(o, pt))
			} else {
				p.Exit = ""
				e.Say(p, "", "", "roger, resume own navigation, report leaving the frequency")
			}
			return
		}
		if q.Intent == "position" && (p.Phase == model.PhDep || p.Phase == model.PhTakeoff) {
			e.Say(p, "", "", "roger")
			return
		}
		if q.Intent == "position" && (p.Phase == model.PhPattern || p.Phase == model.PhCleared) {
			e.Say(p, "", "", "roger, continue")
			return
		}
		if q.Point == "" && p.Via != "" && q.Intent == "position" {
			e.Say(p, "join", p.Rwy, "roger, report point %s", e.F.Point(p.Via).Name)
			return
		}
		e.Vectors.Inbound(p, q)
	case "overhead":
		p.Overhead = true
		e.Vectors.Inbound(p, q)
	case "vectors":
		e.Vectors.WantVectors(p, q)
	case "ifr":
		e.Instruments.WantIFR(p, q)
	case "cancelifr":
		p.StopIFR(false)
		p.Vector = false
		if ground {
			e.Say(p, "", "", "I F R clearance cancelled, say your intentions")
			return
		}
		e.Say(p, "", "", "I F R cancelled, remain V F R, say your intentions")
	case "regime":
		e.Regimes.Regime(p, q)
	case "opsdone":
		e.Say(p, "", "", "roger, say your intentions")
	case "level":
		e.Instruments.Level(p, q, o)
	case "holding":
		e.Instruments.Holding(p, q, o)
	case "orbit":
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return
		}
		e.Say(p, "", "", "orbit %s approved, report complete", geo.SideWord(e.F.PatternSide(e.Dep(p))))
	case "follow":
		if o == nil {
			e.Say(p, "", "", "unable, no radar contact")
			return
		}
		e.Say(p, "", "", "identified, traffic service, %sreport leaving the frequency%s", e.QnhText(), e.TrafficTail(p))
	case "sfo":
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return
		}
		e.SetArr(p, q)
		p.Phase, p.Overhead, p.Kind = model.PhInbound, true, "low"
		e.Say(p, "join", p.Rwy, "simulated flameout approved runway %s, %s%sreport high key", p.Rwy, e.WindText(), e.QnhText())
	case "highkey":
		e.SetArr(p, q)
		p.Phase = model.PhPattern
		e.Say(p, "join", p.Rwy, "roger, runway %s, report low key", p.Rwy)
	case "lowkey":
		e.SetArr(p, q)
		p.Overhead = false
		e.Runway.Landing(p, false)
	case "crossrwy":
		if o != nil && !o.Ground {
			e.Vectors.Inbound(p, q)
			return
		}
		rw := q.Runway
		if e.Ground.AskCross(p, rw) {
			return
		}
		if rw == "" {
			rw = e.Dep(p)
		}
		if t := e.RunwayBusy(p); t != nil {
			e.Say(p, "hold", rw, "hold short runway %s, %s on the runway", rw, traffic.SpokenType(t.Type))
			return
		}
		for _, end := range []string{e.F.RwyA, e.F.RwyB} {
			for _, t := range e.Others(p) {
				if l, d := t.Leg(e.F, end); l == "final" && d < 4*geo.Nm {
					e.Say(p, "hold", rw, "hold short runway %s, traffic %s", rw, model.FinalText(t, d))
					return
				}
			}
		}
		e.Say(p, "hold", rw, "cross runway %s, report vacated", rw)
	case "initial":
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return
		}
		e.SetArr(p, q)
		p.Overhead, p.Phase = true, model.PhPattern
		seq := "number 1"
		if n, a, _ := e.Sequence(p, p.Rwy, 1e9); a != nil {
			seq = e.FollowText(n, a, p.Rwy)
		}
		e.Say(p, "join", p.Rwy, "%s, %s break approved runway %s%s, report base", seq, geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy, e.FlightTail(p, "break"))
	case "break":
		e.SetArr(p, q)
		p.Phase = model.PhPattern
		e.Say(p, "", "", "roger, report base, check gear down")
	case "downwind", "base", "final":
		if p.Pad && air {
			e.Vectors.PadLand(p)
			return
		}
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return
		}
		if o != nil && q.Intent == "final" && (p.IFR.Fix || p.IFR.Talk) {
			if p.IFR.App == model.AppILS {
				e.Instruments.Established(p, o, true)
			}
			return
		}
		e.Vectors.LegReport(p, q)
	case "landing":
		if ground && p.Phase != model.PhCleared {
			e.Say(p, "", "", "you appear to be on the ground, say your request")
			return
		}
		if p.Pad && air {
			e.Vectors.PadLand(p)
			return
		}
		switch {
		case p.Phase == model.PhCleared && !q.Request:
		case p.Phase == model.PhPattern || p.Phase == model.PhCleared:
			e.Runway.Landing(p, false)
		default:
			if o != nil {
				arr, _ := e.Runways()
				if l, d := o.Leg(e.F, arr); l == "final" && d < 5*geo.Nm {
					e.SetArr(p, q)
					p.Phase = model.PhPattern
					e.Runway.Landing(p, false)
					return
				}
			}
			e.Vectors.Inbound(p, q)
		}
	case "goaround":
		if p.IFR.App != "" && air {
			e.Instruments.Missed(p, "roger, ")
			return
		}
		e.Runway.GoAround(p, "roger, ")
	case "abortapp":
		p.StopIFR(true)
		p.Vector, p.Pending, p.Extend = false, "", false
		p.Phase, p.Via, p.Overhead, p.From = model.PhInbound, "", false, ""
		e.Say(p, "", "", "roger, approach cancelled, say your intentions")
	case "vacated":
		if o != nil && o.OnRunway(e.F) {
			e.Say(p, "", "", "you appear to be still on the runway, report when vacated")
			return
		}
		e.Vectors.TaxiBack(p)
	case "leave":
		if p.Phase == model.PhLeft && !q.Request { // final goodbye: no reply
			p.Pre = ""
			return
		}
		if ground {
			e.Say(p, "", "", "frequency change approved, good day")
			return
		}
		p.Phase, p.Pending, p.Vector = model.PhLeft, "", false
		sq := ""
		if p.Code != "" && !p.CodeV { // end of radar service: common code
			sq = e.Regimes.SquawkVFR(p)
		}
		e.Say(p, "", "", "frequency change approved, %sresume own navigation, good day", sq)
	case "wind":
		if w := e.WindText(); w != "" {
			e.Say(p, "", "", "%s", model.Trim(w))
		} else {
			e.Say(p, "", "", "wind information not available")
		}
	case "altimeter":
		if e.QNH > 0 && strings.Contains(q.Norm, "qfe") { // pressure at airfield level
			e.Say(p, "", "", "%s", e.Press("QFE", "QFE", e.QNH-e.F.ElevFt/27.3))
		} else if w := e.QnhText(); w != "" {
			e.Say(p, "", "", "%s", model.Trim(w))
		} else {
			e.Say(p, "", "", "pressure information not available")
		}
	case "info":
		arr, dep := e.Runways()
		r := "runway in use " + arr
		if arr != dep {
			r = "landing runway " + arr + ", departure runway " + dep
		}
		name, _ := e.CurrentAtis()
		e.Say(p, "", "", "%s", model.Trim("information "+name+", "+r+", "+e.WindText()+e.WxText()+e.QnhText()))
	case "trafficq":
		e.Say(p, "", "", "%s", e.TrafficReport(p))
	case "sight":
		if p.Adv != "" {
			p.Visual[p.Adv] = e.Now()
		}
		e.Say(p, "", "", "roger, maintain visual separation")
	case "nocontact":
		t := e.Tr.Others[p.Adv]
		if t == nil || o == nil {
			e.Say(p, "", "", "roger")
			return
		}
		delete(p.Visual, p.Adv)
		e.Say(p, "", "", "roger, %s", e.TrafficText(o, t))
	case "navaid":
		e.Plans.Navaid(p, q, o)
	case "msa":
		e.SafeAlt(p)
	case "progressive":
		e.Ground.Direct(p)
	case "heading":
		if ground && o != nil && (p.Phase == model.PhTaxi || p.Phase == model.PhHold || p.Phase == model.PhRollout) {
			e.Ground.Direct(p)
			return
		}
		if o == nil {
			e.Say(p, "", "", "I do not have your position, proceed visually")
			return
		}
		if pt := e.F.Point(q.Point); pt != nil {
			e.Say(p, "vector", "", "%s", e.ToPoint(o, pt))
			return
		}
		v := e.F.Center().Sub(o.Pos)
		if v.Len() < 2*geo.Nm {
			e.Say(p, "", "", "the field is at your %s, %s", phrase.Clock(v.Hdg(), o.Trk), phrase.Miles(v.Len()))
			return
		}
		e.Say(p, "vector", "", "%s airfield heading %s, %s", e.F.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	case "mayday":
		arr, _ := e.Runways()
		if o != nil {
			// Most direct runway: the emergency comes before the wind.
			if d, c := e.F.Rel(e.F.Other(arr), o.Pos); d > 0 && math.Abs(c) < d {
				arr = e.F.Other(arr)
			}
		}
		if ground {
			e.Say(p, "", "", "roger mayday, emergency services on the way, hold position and report souls on board")
			return
		}
		p.Rwy, p.Phase, p.Pending, p.Kind, p.Vector = arr, model.PhCleared, "", "stop", false
		dir := ""
		if o != nil {
			v := e.F.Center().Sub(o.Pos)
			dir = fmt.Sprintf("field heading %s, %s, ", e.Mag(v.Hdg()), phrase.Miles(v.Len()))
		}
		e.Say(p, "land", "", "roger mayday, %srunway %s, %scleared to land, emergency services standing by%s", dir, arr, e.WindText(), map[bool]string{false: ", squawk 7700"}[e.Transponder.NoXP(p)])
	case "pan":
		p.Kind, p.Overhead = "stop", false
		if ground {
			e.Say(p, "", "", "roger, say your intentions")
			return
		}
		e.SetArr(p, q)
		p.Phase = model.PhPattern
		e.Say(p, "join", p.Rwy, "roger, priority landing, straight-in approach runway %s, %sreport final", p.Rwy, e.WindText())
	case "divert":
		e.Vectors.WantDivert(p, q, o)
	case "fault":
		e.fault(p, q, o)
	case "split":
		e.Wing.Split(p, o)
	case "minfuel":
		e.Runway.MinFuel(p, q, o)
	case "unable":
		e.Say(p, "", "", "roger, say your intentions")
	case "disregard":
		e.Say(p, "", "", "roger")
	case "affirm", "negative", "ack":
		// Acknowledgement: normal radio silence.
	}
}

var reNowReady = phrase.RegexpMust(`\b(?:ready|lined up|takeoff)\b`)

// Tick is called once per second.
func (e *Engine) Tick() {
	now := e.Now()
	e.Tr.Prune(now)
	e.sideTick()
	e.Codes.AuthTick()
	e.Orders.IaTraffic()
	e.Strips.PickStrip()
	e.Surprises.SurpriseTick()
	e.Strips.ClosedTick()
	if len(e.Zones.NoFly) > 0 {
		p := e.Pilots["own"]
		e.Zones.ZoneWatch(e.Tr.Own, p == nil || now.Sub(p.LastAt) > 5*time.Second)
	}
	for _, p := range e.Pilots {
		if !p.Contacted || p.Phase == model.PhLeft {
			continue
		}
		o := e.Track(p)
		quiet := now.Sub(p.LastAt) > 5*time.Second // let the pilot answer
		if p.Pending == "takeoff" && quiet {
			why, free := e.Runway.TakeoffBlock(p, p.Rwy)
			if why != "" || p.Phase == model.PhLineup && !e.Aligned(p) {
				p.ClearAt = time.Time{}
			} else if p.ClearAt.IsZero() {
				p.ClearAt = now
			} else if now.Sub(p.ClearAt) > e.Runway.LineWait(p) {
				if p.Phase == model.PhLineup || p.Rush || !free || desk.HeloPad(e.F, o) || o != nil && o.OnRunway(e.F) {
					e.Runway.ClearTakeoff(p)
				} else {
					e.Runway.LineUp(p)
				}
			}
		}
		if o == nil {
			if p.Pending == "landing" && quiet && e.RunwayBusy(p) == nil {
				e.Runway.Landing(p, true)
			}
			continue
		}
		if e.nordoTick(p, o) {
			continue
		}
		e.Plans.PlanTick(p, o, quiet)
		e.Slotter.SlotTick(p, o, quiet)
		e.FixTick(p, quiet)
		e.relieve(p, o, quiet)
		e.watch(p, o, quiet)
		e.xpWatch(p, o, quiet)
		e.LowAlert(p, o)
		e.emergencyCode(p, o, quiet)
		e.gearWatch(p, o)
		if !o.Ground && o.Agl(e.F) > 300 && p.Rule != "T" && (p.Phase == model.PhEnroute || o.Pos.Sub(e.F.Center()).Len() < 20*geo.Nm) {
			e.Conflicts(p, o)
		}
	}
}

func (e *Engine) watch(p *model.Pilot, o *traffic.Track, quiet bool) {
	now := e.Now()
	// A handoff only binds the next position for the current phase.
	if p.From == station.Approach && (o.Ground || p.Phase == model.PhDep || p.Phase == model.PhLeft) || p.From == station.Ground && !o.Ground {
		p.From = ""
	}
	if p.Phase == model.PhEnroute {
		e.Regimes.RouteWatch(p, o, quiet)
		return
	}
	if e.Instruments.IfrWatch(p, o, quiet) {
		return
	}
	radar := p.IFR.App == model.AppRadar
	if !radar && p.Svc != "" && p.Svc != station.Tower && (p.Phase == model.PhPattern || p.Phase == model.PhCleared || p.Phase == model.PhLineup) || p.Svc == station.Ground && !o.Ground {
		// The pilot has not switched to tower: remind them without clearing anything.
		if quiet && e.Once(p, "handoff", time.Minute) {
			e.Wrong(p, station.Tower)
		}
		return
	}
	if (p.Phase == model.PhPattern || p.Phase == model.PhCleared) && e.Strips.WrongStrip(p, o, quiet) {
		return
	}
	e.Ground.Crossing(p, o)
	onRwy := o.OnRunway(e.F)
	away := o.Pos.Sub(e.F.Center()).Len()
	switch p.Phase {
	case model.PhTaxi, model.PhHold:
		e.Ground.Strayed(p, o)
		if !o.Ground {
			p.Phase, p.Pending = model.PhDep, ""
			return
		}
		if onRwy && o.GS > 2 && e.Once(p, "incursion", 90*time.Second) {
			p.Phase = model.PhLineup
			if why, _ := e.Runway.TakeoffBlock(p, p.Rwy); why != "" {
				e.Say(p, "", "", "you have entered the runway without clearance, vacate immediately, traffic %s", why)
				p.Phase = model.PhHold
			} else {
				e.Say(p, "hold", p.Rwy, "you have entered the runway without clearance, hold position, report ready for departure")
			}
		}
	case model.PhLineup:
		if o.GS > 45 && e.Once(p, "roll", time.Minute) {
			if why, _ := e.Runway.TakeoffBlock(p, p.Rwy); why != "" {
				e.Say(p, "", "", "stop immediately, you are not cleared for takeoff, traffic %s", why)
			} else {
				p.Phase, p.Pending = model.PhTakeoff, ""
				e.Say(p, "", "", "no takeoff clearance was issued, runway is clear, continue")
			}
		}
	case model.PhTakeoff:
		if !o.Ground && o.Agl(e.F) > 150 {
			p.Phase, p.Touched = model.PhDep, false
			if p.Circuits {
				p.Phase = model.PhPattern
			}
		}
	case model.PhDep:
		if p.IFR.On && p.Svc == station.Tower && away > 3*geo.Nm && quiet {
			if e.Once(p, "handoff", time.Minute) {
				e.Say(p, "contact", "", "%s", e.Handoff(p, station.Approach, ""))
			}
			return
		}
		if d := p.IFR.Dest; p.Reg != "" && p.Svc != "" && away > 15*geo.Nm && quiet || p.IFR.On && d != nil && d != e.F.Main() && p.Svc != "" && away > 15*geo.Nm && quiet && e.Regimes.ToField(d).Sub(o.Pos).Len() > 40*geo.Nm {
			// Far from any airfield: the en-route unit for the flight rules takes over.
			if p.Reg == "" {
				p.Reg = station.CAG
			}
			if p.Rule == "" {
				p.Rule = "V"
			}
			svc := station.OfRegime(p.Reg)
			p.Phase, p.Want = model.PhEnroute, &nlu.Parsed{Intent: "regime", Score: 1, Request: true, Norm: strings.ToLower(p.Reg)}
			p.Zone = geo.ZoneOf[e.F]
			if p.Zone.Old {
				p.Phase = model.PhLeft
				e.Say(p, "", "", "resume own navigation, frequency change approved, good day")
				return
			}
			e.Transfer(p, svc)
			e.Say(p, "contact", "", "%s, good day", e.Contact(p, p.Zone.Station(svc), e.ZoneFreqs(p.Zone, svc)))
			return
		}
		if d := p.IFR.Dest; p.IFR.On && d != nil && away > 15*geo.Nm && quiet {
			p.Phase = model.PhLeft
			if d == e.F.Main() {
				p.Phase = model.PhInbound
				return
			}
			e.Say(p, "contact", "", "%s, good day", e.Contact(p, d.Name+" Approach", d.Freqs(station.Approach)))
			return
		}
		if p.Reg != "" && p.Svc != "" {
			return
		}
		if away > 10*geo.Nm && quiet {
			p.Phase = model.PhLeft
			e.Say(p, "", "", "leaving %s control zone, resume own navigation, frequency change approved, good day", e.F.Name)
		}
	case model.PhInbound:
		if p.Pad {
			return
		}
		if p.Vector && quiet {
			e.Vectors.Vector(p, o, "")
			return
		}
		if pt := e.F.Point(p.Via); pt != nil && (o.Pos.Sub(pt.Pos).Len() < 0.8*geo.Nm || away < pt.Pos.Sub(e.F.Center()).Len()-0.5*geo.Nm) {
			// Point passed without a report: ATC carries on by itself.
			if p.ViaAt.IsZero() {
				p.ViaAt = now
			} else if quiet && now.Sub(p.ViaAt) > 12*time.Second {
				e.Vectors.Inbound(p, nlu.Parsed{Point: pt.Key})
				return
			}
		}
		e.Vectors.AutoFinal(p, o, quiet)
	case model.PhPattern:
		if p.Extend {
			if l, _ := o.Leg(e.F, p.Rwy); l == "final" || l == "base" {
				p.Extend = false
			} else if e.Squeeze(p, o) == nil && quiet {
				p.Extend = false
				e.Say(p, "join", p.Rwy, "turn base now, runway %s, report final", p.Rwy)
			}
		}
		e.Vectors.AutoFinal(p, o, quiet)
	case model.PhCleared:
		l, d := o.Leg(e.F, p.Rwy)
		if !o.Ground && l == "final" && d < 1.3*geo.Nm && o.Agl(e.F) < 900 && !p.Touched {
			if t := e.RunwayBusy(p); t != nil && t.GS < 40 || t != nil && d < 0.5*geo.Nm {
				e.Runway.GoAround(p, "")
				return
			}
			if n, _, gap := e.Sequence(p, p.Rwy, d); n > 1 && gap > 0 && gap < 0.5*geo.Nm {
				e.Runway.GoAround(p, "too close to preceding traffic, ")
				return
			}
		}
		if onRwy {
			p.Touched = true
			if p.Kind == "stop" && o.GS < 60 && o.GS > 0 {
				p.Phase, p.Landed = model.PhRollout, true
				p.StopIFR(false)
				e.Say(p, "taxi", "", "%s, %s", e.Runway.Vacate(p.Rwy), e.Runway.WhenVacated(p))
				return
			}
		}
		dd, _ := e.F.Rel(p.Rwy, o.Pos)
		if !o.Ground && -dd > 600 && o.VS > 200 && (p.Touched || -dd > e.F.Length*0.6) && math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) < 60 && o.Agl(e.F) > 150 {
			// Go-around, touch-and-go or low pass finished.
			if p.IFR.App != "" {
				e.Instruments.Missed(p, "")
				return
			}
			p.Phase, p.Touched, p.Pending = model.PhPattern, false, ""
			e.Say(p, "join", p.Rwy, "%s-hand circuit runway %s, report downwind", geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
		}
	}
}

// Words returns the words to favour in speech recognition.
func (e *Engine) Words() []string {
	var l []string
	seen := map[string]bool{}
	add := func(score float64, ws ...string) {
		for _, w := range ws {
			if k := strings.ToLower(w); w != "" && !seen[k] {
				seen[k] = true
				l = append(l, fmt.Sprintf("%s :%.1f", w, score))
			}
		}
	}
	for _, p := range e.Pilots {
		for _, n := range slices.Concat(p.Names, p.Crew) {
			add(HotName, phrase.Spoken(n))
		}
		add(HotName, phrase.Spoken(p.Callsign))
		if w := strings.Fields(phrase.Spoken(p.Callsign)); len(w) > 0 {
			add(HotName, w[0])
		}
	}
	add(HotName, e.F.Name+" Tower", e.F.Name+" Ground", e.F.Name+" Approach", e.F.Name, geo.ZoneOf[e.F].Civ, geo.ZoneOf[e.F].Mil, e.SideName(station.Awacs), "bogey dope", "picture", "declare", "Marshal", "Hornet ball")
	for _, f := range geo.Fields {
		if f.Map == e.F.Map && f != e.F.Main() && f.Local(e.F.Lat, e.F.Lon).Len() < 150*geo.Nm && len(l) < 40 {
			add(HotName, f.Name)
		}
	}
	for _, p := range e.F.Points {
		add(HotName, "point "+p.Name)
		if !nlu.Directions[p.Key] {
			add(HotName, p.Name)
		}
	}
	for _, r := range []string{e.F.RwyA, e.F.RwyB} {
		add(HotPhrase, "runway "+strings.TrimSpace(phrase.Spoken(r)))
	}
	add(HotPhrase, "gear down", "initial", "on final", "downwind", "overhead break", "touch and go", "going around", "ready for departure", "ready for line-up", "request taxi", "request landing", "runway vacated", "holding short", "in sight", "nautical miles")
	return l
}

var HotName, HotPhrase = 1.0, 0.7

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
