package nlu

import (
	"slices"
	"strings"

	"ogma/internal/domain/phrase"
)

// What docs/adr/0015 proposes, measured by tools/weigh. The engine does not use it yet.

// Act is what a message does, whatever it is about.
type Act string

// The acts, in the order they are looked for: a message with an emergency and a refusal is an emergency.
const (
	Emergency Act = "emergency"
	Refusal   Act = "refusal"
	Question  Act = "question" // asks for information: a wrong answer clears nobody
	Answer    Act = "answer"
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

// Weighing is what the words of a message support.
type Weighing struct {
	Act  Act
	Left []string // words that neither the request nor the common words of the radio explain
}

// Clear tells whether a request may be carried out without asking.
func (w Weighing) Clear() bool { return w.Act != Request || len(w.Left) == 0 }

// Weigh reads a message that was understood as q.
func Weigh(q Parsed) Weighing {
	intent := q.Intent
	n := reDescent.ReplaceAllString(reFuture.ReplaceAllString(q.Norm, "will report"), "descending $1 $2")
	found := intentScores(&Parsed{Request: reReq.MatchString(n)}, n)
	act := ActOf(intent)
	if act != Emergency && found["sfo"] == 0 && found["efato"] == 0 {
		for in := range found {
			if ActOf(in) == Emergency {
				return Weighing{Act: Emergency}
			}
		}
	}
	if act != Request {
		return Weighing{Act: act}
	}
	name := strings.Fields(strings.ToLower(q.Local)) // the local procedure named, "dream departure"
	left := slices.DeleteFunc(unexplained(n, intent, found), func(w string) bool { return slices.Contains(name, w) })
	return Weighing{Act: act, Left: left}
}

// reSaysYes: a yes, maybe with the request again. "Is that correct", "roger" and "that is right, hold on" are not.
var reSaysYes = phrase.RegexpMust(`^(?:(?:and|uh|um|er|ok|okay) )*(?:(?:that is|thats) )?(?:affirm\w*|yes|yeah|yep|correct|right|confirm\w*|agreed?)\b`)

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
	// "Confirm taxi" is a yes, "confirm QNH" is another question.
	if strings.HasPrefix(q.Norm[m[0]:m[1]], "confirm") && intentScores(&Parsed{}, rest)[asked] == 0 {
		return false
	}
	w := Weigh(Parsed{Norm: rest, Intent: asked})
	return w.Act == Request && w.Clear() || ActOf(asked) != Request && w.Act == ActOf(asked)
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
	return left
}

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
