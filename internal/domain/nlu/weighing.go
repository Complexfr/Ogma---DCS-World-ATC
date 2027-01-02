package nlu

import (
	"slices"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/phrase"
)

// When in doubt, ATC does not act (docs/adr/0015): what a message does is looked for before what it is about, and
// a request is only carried out if each of its words is explained.

// Act is what a message does, whatever it is about.
type Act string

// The acts, in the order they are looked for: a message with an emergency and a refusal is an emergency.
const (
	Emergency Act = "emergency"
	Refusal   Act = "refusal"
	Question  Act = "question" // asks for information: a wrong answer clears nobody
	Answer    Act = "answer"
	Readback  Act = "readback"
	Request   Act = "request" // everything else, a position report included: ATC may clear the aircraft
)

// acts lists the intents that are not requests. An intent that is missing here is guarded like a request.
var acts = map[string]Act{
	"mayday": Emergency, "pan": Emergency, "emdescent": Emergency, "fault": Emergency, "minfuel": Emergency, "hung": Emergency, "assist": Emergency,

	"unable": Refusal, "disregard": Refusal, "notready": Refusal, "cancel": Refusal, "abortapp": Refusal, "negative": Refusal,
	"standby": Refusal, "nocontact": Refusal,

	"affirm": Answer, "ack": Answer, "hello": Answer,

	"flightplan": Question, "transq": Question, "slotq": Question, "freqq": Question, "codeq": Question, "radiocheck": Question,
	"sayagain": Question, "altq": Question, "wind": Question, "altimeter": Question, "info": Question, "trafficq": Question,
	"navaid": Question, "msa": Question, "heading": Question, "eta": Question, "myposition": Question, "colour": Question,
	"rwydata": Question, "rwycond": Question, "timeq": Question, "circuitq": Question, "myalt": Question, "number": Question,
	"rwystate": Question, "bird": Question, "pirep": Question, "souls": Question, "progressive": Question, "altreport": Question,
}

// ActOf gives the act of an intent.
func ActOf(intent string) Act {
	if a, ok := acts[intent]; ok {
		return a
	}
	return Request
}

// helps are the requests that already deal with the failure they are made for: "brake failure, request cable".
var helps = map[string]bool{"cable": true, "bird": true, "nordo": true, "divert": true}

// asides are refusals of something else than a request: "negative contact", or "negative" before the request
// that replaces the one ATC had understood.
var asides = map[string]bool{"negative": true, "nocontact": true}

// strongest gives the intent of an act with the best score, empty if none is heard.
func strongest(score map[string]float64, act Act) (best string) {
	top := config.Hearing.Heard
	for in, s := range score {
		if ActOf(in) == act && (act != Refusal || !asides[in]) && (s > top || s == top && in < best) {
			best, top = in, s
		}
	}
	return best
}

// arrange puts an emergency first, then a refusal, whatever the scores. What a message takes back is never what it
// asks for: "cancel takeoff", "we cannot taxi".
func arrange(p *Parsed, n string, score map[string]float64) {
	takes := func(in string) {
		p.Alt, p.AltScore = p.Intent, p.Score
		p.Intent, p.Score = in, max(score[in], config.Hearing.Sure)
	}
	if in := strongest(score, Emergency); in != "" && !trains(score) {
		if ActOf(p.Intent) != Emergency && (!helps[p.Intent] || Declares(n) && p.Intent != "bird") {
			takes(in)
		}
		return
	}
	if p.Request || ActOf(p.Intent) != Request {
		return // "cancel the break, request a low pass": the words left are weighed
	}
	if in := strongest(score, Refusal); in != "" {
		takes(in)
		return
	}
	if p.Score < config.Hearing.Heard {
		return // nothing that a word could turn round
	}
	left := strings.Join(unexplained(n, p.Intent, score), " ")
	switch {
	case reTakesBack.MatchString(left):
		takes("disregard")
	case reDenies.MatchString(left):
		takes("unable")
	}
}

// trains tells whether the emergency is an exercise.
func trains(score map[string]float64) bool { return score["sfo"] > 0 || score["efato"] > 0 }

// Words that turn a request round when nothing else explains them. "No" and "without" may speak of a detail: they
// are only not explained, and ATC asks.
var (
	reTakesBack = phrase.RegexpMust(`\b(?:cancel\w*|abort\w*|disregard|forget|scrub\w*|annul\w*|abandon\w*)\b`)
	reDenies    = phrase.RegexpMust(`\b(?:not|never|unable|cannot|refus\w*|cant|dont|wont|isnt|arent|wasnt|didnt|doesnt|havent|hasnt|couldnt|wouldnt|shouldnt|ne|pas|jamais|impossible)\b`)
)

// Weighing is what the words of a message support.
type Weighing struct {
	Act  Act
	Left []string // words that neither the request nor the common words of the radio explain
}

// Clear tells whether a request may be carried out without asking.
func (w Weighing) Clear() bool { return w.Act != Request || len(w.Left) == 0 }

// reSpaced: the time between two aircraft. "Ready in 10 seconds" waits.
var reSpaced = phrase.RegexpMust(`\b\d{1,3} seconds? interval\b`)

// Weigh reads a message that was understood as q.
func Weigh(q Parsed) Weighing {
	n := reDescent.ReplaceAllString(reFuture.ReplaceAllString(q.Norm, "will report"), "descending $1 $2")
	n = strings.ReplaceAll(reSpaced.ReplaceAllString(n, "interval"), "touch down", "touch")
	found := intentScores(&Parsed{Request: reReq.MatchString(n)}, n)
	act := ActOf(q.Intent)
	if act != Emergency && !trains(found) && !helps[q.Intent] && strongest(found, Emergency) != "" {
		return Weighing{Act: Emergency}
	}
	if act != Request {
		return Weighing{Act: act}
	}
	name := strings.Fields(q.LocalSaid) // the local procedure named, "dream departure"
	left := slices.DeleteFunc(unexplained(n, q.Intent, found), func(w string) bool { return slices.Contains(name, w) })
	return Weighing{Act: act, Left: left}
}

// reSaysYes: a yes, maybe with the request again. "Is that correct", "roger" and "that is right, hold on" are not.
var reSaysYes = phrase.RegexpMust(`^(?:(?:and|uh|um|er|ok|okay|roger) )*(?:(?:that is|thats) )?(?:affirm\w*|yes|yeah|yep|correct|right|confirm\w*|agreed?|positive)\b`)

// AfterName drops a first word that means nothing: a callsign that was misheard, "Cultureman, confirm".
func AfterName(norm string) string {
	w, rest, more := strings.Cut(norm, " ")
	if !more || common(w) || reNo.MatchString(w) || reDenies.MatchString(w) || reTakesBack.MatchString(w) || reSaysYes.MatchString(w) {
		return norm
	}
	return rest
}

// SaysYes tells whether a whole message is a yes: nothing else is left in it, apart from the request that
// was asked about.
func SaysYes(q Parsed, asked string) bool {
	m := reSaysYes.FindStringIndex(q.Norm)
	if m == nil {
		return false
	}
	rest := strings.TrimSpace(reSaysYes.ReplaceAllString(strings.TrimSpace(q.Norm[m[1]:]), ""))
	if rest == "" {
		return true
	}
	found := intentScores(&Parsed{}, rest)
	// "Confirm taxi" is a yes, "confirm QNH" is another question.
	if strings.HasPrefix(q.Norm[m[0]:m[1]], "confirm") && found[asked] == 0 {
		return false
	}
	if ActOf(asked) != Refusal && strongest(found, Refusal) != "" {
		return false // "yes, hold on"
	}
	w := Weigh(Parsed{Norm: rest, Intent: asked})
	return w.Act == Request && w.Clear() || ActOf(asked) != Request && w.Act == ActOf(asked)
}

var (
	reNo    = phrase.RegexpMust(`\b(?:negative|no|nope|non|negatif|never mind|disregard|cancel|abort|unable|cannot|cant|not|dont|incorrect|wrong)\b`)
	rePlain = phrase.RegexpMust(`\b(?:that|thats|is|it|this|we|i|do|did|to|the|a|our|my|for|sir|maam|thanks|thank|you|please|roger|ok|okay|and|uh|um|er|now|yet|correct|right|affirm\w*|yes|ready|want|need|request\w*|cleared|engines?)\b`)
)

// SaysNo tells whether a whole message is a no: "negative", "cancel taxi", "that is not correct". "Two, cancel
// attack" is for the wingman, and "abort mission" says nothing of what was asked.
func SaysNo(q Parsed, asked string) bool {
	if !reNo.MatchString(q.Norm) {
		return false
	}
	rest := strings.Join(strings.Fields(rePlain.ReplaceAllString(reNo.ReplaceAllString(q.Norm, " "), " ")), " ")
	return rest == "" || matches(asked, rest) && len(unexplained(rest, asked, map[string]float64{})) == 0
}

// unexplained gives the words of n that no request found in it accounts for. A refusal explains nothing: its
// words are left, and the request waits.
func unexplained(n, intent string, found map[string]float64) (left []string) {
	known := make([]bool, len(n))
	for _, s := range spans() {
		if s.intent != intent && (found[s.intent] == 0 || ActOf(s.intent) == Refusal) {
			continue
		}
		for _, m := range s.re.FindAllStringSubmatchIndex(n, -1) {
			s.mark(known, m)
		}
	}
	typical := strings.Fields(nearest(n, intent))
	at := 0
	for _, w := range strings.Fields(n) {
		at += strings.Index(n[at:], w)
		whole := !slices.Contains(known[at:at+len(w)], false)
		if !whole && !common(w) && !slices.Contains(typical, w) {
			left = append(left, w)
		}
		at += len(w)
	}
	if m := reWonders.FindString(n); m != "" && !known[0] {
		if w := strings.Fields(m)[0]; !slices.Contains(typical, w) {
			left = append(left, w)
		}
	}
	return left
}

// reWonders: the pilot wonders, or waits, "do we need a startup", "is the hornet inbound", "hold the taxi". "Can we
// taxi" asks for it.
var reWonders = phrase.RegexpMust(`^(?:(?:do|does|did|is|are|am|was|were) (?:we|i|you|they|the|it|that)|hold (?:the|our|my)) `)

// nearest gives the typical phrase of the intent that looks like n, if it is what made it understood.
func nearest(n, intent string) (best string) {
	top := 0.5
	for _, e := range examples[intent] {
		if s := similarity(n, e); s > top {
			best, top = e, s
		}
	}
	return best
}
