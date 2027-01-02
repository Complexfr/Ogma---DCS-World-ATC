package atc

import (
	"regexp"
	"slices"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// ---- Pilot messages --------------------------------------------------

// Absurd is the tolerance of what makes no sense where the aircraft is: nothing misheard, or learned, becomes it.
const Absurd = -1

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
	e.tolerate(p, m)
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

// tolerate notes the sound distance tolerated depending on the phase ("~" keys): what is expected gets through more
// easily, what would be absurd never does.
func (e *Engine) tolerate(p *model.Pilot, m map[string]float64) {
	near := func(in ...string) {
		for in := range phrase.Asked() {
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
	for in := range phrase.Asked() {
		if !e.fits(p, in) {
			m["~"+in] = Absurd
		}
	}
}

// Hear handles a pilot transmission, then has it graded.
func (e *Engine) Hear(p *model.Pilot, text string) nlu.Parsed {
	last, first := "", !p.Greeted && !p.Contacted || p.New
	if p.Due(e.Now()) {
		last = p.Last
	}
	q := nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)
	p.TalkAt, p.Said, p.Replied = e.Now(), text, true
	p.Hail = q.Svc
	g := p.Grade(text, q, last, first)
	for i := range g.Tips {
		if e.French {
			g.Tips[i] = french.FrTips.Replace(g.Tips[i])
		}
	}
	e.Grade(p, g)
	if e.Persona(p).Strict && slices.Contains(g.Keys, "mots") && e.Once(p, "strict", config.Talk.StrictEvery) {
		p.Pre = "use standard phraseology, "
	}
	return e.hear(p, text)
}

// route hands an understood request to the position that handles it.
func (e *Engine) route(p *model.Pilot, q nlu.Parsed) {
	if p.Svc == station.Info {
		if !e.Information.Heard(p, q) {
			e.act(p, q)
		}
		return
	}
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
	bare := q.Score < config.Hearing.Heard && len(strings.Fields(q.Norm)) < 4 || q.Intent == "hello" || q.Intent == "ack" ||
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

// echoed counts the pilot's useful words and those that come from an
// instruction; other counts those that come from a part other than "report ...".
func (e *Engine) echoed(p *model.Pilot, told, said string) (words, same, other int) {
	var q nlu.Parsed
	last := " " + plainest(nlu.Normalize(told, "", e.F, &q)) + " "
	rest := ""
	for _, x := range strings.Split(told, ", ") {
		if !desk.ReTold.MatchString(x) {
			var r nlu.Parsed
			rest += " " + plainest(nlu.Normalize(x, "", e.F, &r)) + " "
		}
	}
	name := " " + nlu.Joined(e.F.Name) + " " + nlu.PlainText(p.Callsign) + " " + reNotDigit.ReplaceAllString(p.Callsign, "") + " "
	for _, w := range strings.Fields(reFiller.ReplaceAllString(plainest(said), " ")) {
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

var (
	reNotDigit  = regexp.MustCompile(`\D+`)
	reThousands = regexp.MustCompile(`\b(\d{1,2}) thousand(?: (\d) hundred)?\b`)
	reJoined    = regexp.MustCompile(`\b(\d{3})(\d{1,2}) thousand\b`)
	reDecimal   = regexp.MustCompile(`\b(\d{3}) decimal (\d{1,3})\b`)
	reVerbing   = regexp.MustCompile(`\b(climb|descend|maintain|proceed|hold|report|contact|depart|turn|join|follow|continu)ing\b`)
)

// plainest writes the same instruction in the same way: "descending 3 thousand" and "descend 3000".
func plainest(s string) string {
	s = reVerbing.ReplaceAllString(strings.ReplaceAll(s, "switching", "contact"), "$1")
	s = strings.NewReplacer("v m c", "vmc", "v and c", "vmc", " max ", " maximum ").Replace(s)
	s = reJoined.ReplaceAllString(s, "$1 $2 thousand") // "270, 3 thousand"
	s = reDecimal.ReplaceAllString(s, "$1.$2")
	return reThousands.ReplaceAllStringFunc(s, func(x string) string {
		m := reThousands.FindStringSubmatch(x)
		if m[2] == "" {
			return m[1] + "000"
		}
		return m[1] + m[2] + "00"
	})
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
