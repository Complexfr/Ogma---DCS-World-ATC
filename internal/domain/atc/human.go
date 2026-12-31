package atc

import (
	"fmt"
	rand "math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// ---- Controller mistakes -------------------------------------------------------
//
// Rare, never in an emergency, always corrected: the controller either corrects at
// once ("correction"), or fixes a pressure a few seconds later.

const slipEvery = 6 * time.Minute

var (
	reSlip    = regexp.MustCompile(`\b(runway|piste|heading|cap|squawk|transpondez) (\d{4}|\d{3}|\d{2}[LRC]?)\b`)
	rePress   = regexp.MustCompile(`\bQNH (\d{3,4})( hectopascals)?\b`)
	reUrgent  = regexp.MustCompile(`(?i)go around|remettez les gaz|immediately|immédiatement|alert|cancel|annulez|closed|fermée|mayday|traffic|trafic|correction|authenti`)
	reLastNum = regexp.MustCompile(`(\d)-(\d)$`)
)

func swapped(s string) string {
	b := []byte(s)
	for i := len(b) - 1; i > 0; i-- {
		if b[i] != b[i-1] && b[i] <= '9' && b[i-1] <= '9' {
			b[i], b[i-1] = b[i-1], b[i]
			return string(b)
		}
	}
	return ""
}

// Slip sometimes puts a corrected mistake into a message.
func (e *Engine) Slip(p *Pilot, text string) string {
	now := e.Now()
	if !e.Slips || p.IFR.Talk || p.Fix != "" || now.Sub(e.slipAt) < slipEvery || reUrgent.MatchString(text) || rand.IntN(12) > 0 {
		return text
	}
	t := e.SlipAs(p, text, rand.IntN(3))
	if t != text {
		e.slipAt = now
	}
	return t
}

func (e *Engine) SlipAs(p *Pilot, text string, kind int) string {
	if kind == 2 { // wrong pressure, corrected later
		if m := rePress.FindStringSubmatchIndex(text); m != nil {
			v, _ := strconv.Atoi(text[m[2]:m[3]])
			bad := fmt.Sprint(v + 10)
			p.Fix, p.fixBad, p.fixAt = "correction, "+text[m[0]:m[1]], bad, e.Now().Add(9*time.Second)
			return text[:m[2]] + bad + strings.TrimSuffix(text[m[3]:m[1]], " hectopascals") + text[m[1]:]
		}
		kind = 0
	}
	if kind == 1 { // wrong callsign
		if m := reLastNum.FindStringSubmatch(p.Callsign); m != nil && strings.HasPrefix(text, p.Callsign+", ") {
			n := int(m[2][0]-'0')%4 + 1
			return strings.TrimSuffix(p.Callsign, m[2]) + fmt.Sprint(n) + ", correction, " + text
		}
	}
	m := reSlip.FindStringSubmatchIndex(text)
	if m == nil {
		return text
	}
	word, num := text[m[2]:m[3]], text[m[4]:m[5]]
	bad := swapped(num)
	if word == "runway" || word == "piste" {
		bad = e.F.Other(num)
	}
	if v, err := strconv.Atoi(bad); err != nil && word != "runway" && word != "piste" || (word == "heading" || word == "cap") && v > 360 || bad == num || bad == "" {
		return text
	}
	return text[:m[0]] + word + " " + bad + ", correction, " + text[m[0]:]
}

// fixTick corrects the wrong pressure given.
func (e *Engine) fixTick(p *Pilot, quiet bool) {
	if p.Fix != "" && quiet && e.Now().After(p.fixAt) {
		s := p.Fix
		p.Fix = ""
		e.say(p, "", "", "%s", s)
	}
}

// caught: the pilot points out or repeats the wrong pressure.
func (e *Engine) Caught(p *Pilot, norm string) bool {
	if p.Fix == "" || !strings.Contains(norm, p.fixBad) {
		return false
	}
	s := p.Fix
	p.Fix = ""
	e.say(p, "", "", "my mistake, %s", s)
	return true
}

// ---- Shift change --------------------------------------------------------------

// shift is a position's turn of duty: the voice and the personality change.
type shift struct {
	n  int
	At time.Time // next shift change
}

func SeatKey(e *Engine, svc string) string {
	if svc == "" {
		svc = station.Tower
	}
	if station.IsSide(svc) || station.EnRoute(svc) {
		return e.F.Map + "|" + svc
	}
	return e.F.Main().Name + "|" + svc
}

func (e *Engine) shiftOf(svc string) int {
	if e.Air == nil || e.Air.Shifts[SeatKey(e, svc)] == nil {
		return 0
	}
	return e.Air.Shifts[SeatKey(e, svc)].n
}

// relieve changes the controller of a position when their shift ends, outside any
// delicate moment, and the new one introduces themselves.
func (e *Engine) relieve(p *Pilot, o *traffic.Track, quiet bool) {
	if !e.Relief || !p.Greeted {
		return
	}
	k, now := SeatKey(e, p.Svc), e.Now()
	s := e.Air.Shifts[k]
	long := func() time.Time { return now.Add(time.Duration(30+rand.IntN(25)) * time.Minute) }
	if s == nil {
		if e.Air.Shifts == nil {
			e.Air.Shifts = map[string]*shift{}
		}
		e.Air.Shifts[k] = &shift{At: long()}
		return
	}
	if now.Before(s.At) {
		return
	}
	switch p.Phase {
	case PhCleared, PhTakeoff, PhLineup, PhRollout:
		return
	}
	if !quiet || p.IFR.Talk || p.Pending != "" || p.LastKind != "" && now.Sub(p.LastAt) < 40*time.Second {
		return
	}
	if o != nil && !o.Ground && p.Rwy != "" {
		if l, _ := o.Leg(e.F, p.Rwy); l == "final" || l == "base" {
			return
		}
	}
	s.n, s.At = s.n+1, long()
	if now.Sub(p.TalkAt) > 15*time.Minute {
		return // nobody is talking: the shift change goes unnoticed
	}
	what := "go ahead with your requests"
	switch p.Phase {
	case PhInbound, PhPattern:
		if p.Rwy != "" {
			what = "continue for runway " + p.Rwy
		}
	case PhTaxi:
		what = "continue taxi"
	case PhHold:
		what = e.readyCall(p)
	}
	e.say(p, "", "", "new controller on this frequency, I have your details, %s", what)
}
