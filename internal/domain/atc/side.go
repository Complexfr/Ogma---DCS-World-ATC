package atc

import (
	"math"
	"slices"
	"strings"
	"time"

	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

// SideListener finds the station without an airfield listening on one of the frequencies.
func (e *Engine) SideListener(tuned []float64) string {
	for _, svc := range append(slices.Clip(station.Sides), station.Guard) {
		for _, x := range e.StationFreqs(svc) {
			if slices.ContainsFunc(tuned, func(t float64) bool { return math.Abs(x-t) < 0.012 }) {
				return svc
			}
		}
	}
	return ""
}

// Addressed tells which station without an airfield a message is for, when
// frequencies do not count.
func (e *Engine) Addressed(text string) string {
	if geo.SideFreqs[e.F.Map] == nil {
		return ""
	}
	t := nlu.PlainText(text)
	if e.said != "" {
		if x := french.FromFrenchSide(station.Awacs, e.said); x != "" {
			t = x
		}
	}
	w := strings.Fields(t)
	head := strings.Join(w[:min(len(w), 7)], " ")
	switch {
	case nlu.ReBoatApp.MatchString(head):
		return station.BoatApp
	case nlu.ReGuard.MatchString(t):
		return station.Guard
	case nlu.ReBoat.MatchString(head):
		return station.Boat
	case reJtac.MatchString(head):
		return station.Jtac
	case reRange.MatchString(head):
		return station.Range
	case nlu.ReMarshal.MatchString(head):
		return station.Marshal
	case nlu.ReMagic.MatchString(head), e.Awacs != "" && strings.Contains(head+" ", strings.ToLower(e.Awacs)+" "):
		return station.Awacs
	}
	q := nlu.Parsed{}
	nlu.Normalize(text, e.names(), e.F, &q)
	if q.Station != nil || q.Svc != "" {
		return ""
	}
	if in := nlu.PickOrder(nlu.AwacsOrders, t, 0); in == "dope" || in == "picture" || in == "declare" {
		return station.Awacs
	}
	if e.said != "" && e.SideLast != "" {
		if x := french.FromFrenchSide(e.SideLast, e.said); x != "" {
			t = x
		}
	}
	if e.SideLast != "" && e.Now().Sub(e.SideAt) < 90*time.Second && nlu.PickOrder(nlu.OrdersOf(e.SideLast), t, 0) != "" {
		return e.SideLast
	}
	return ""
}

func (e *Engine) names() string {
	if p := e.Pilots["own"]; p != nil {
		return p.Accepted()
	}
	return ""
}

// SidePilot returns the contact with a station without an airfield.
func (e *Engine) SidePilot(svc string) *Pilot {
	id := station.Boat
	if station.OwnStation(svc) {
		id = svc
	}
	p := e.Side[id]
	if p == nil {
		p = &Pilot{ID: id, Told: map[string]time.Time{}, visual: map[string]time.Time{}, mates: map[string]time.Time{}}
		e.Side[id] = p
	}
	if own := e.Pilots["own"]; own != nil {
		p.Names, p.Crew, p.Flight = own.Names, own.Crew, own.Flight
		if p.Callsign == "" {
			p.Callsign = own.Callsign
		}
	}
	return p
}

func (e *Engine) HearSide(svc, text string) string {
	if !station.OwnStation(svc) && e.carrier() == nil {
		return "aucun porte-avions visible dans cette mission"
	}
	raw := text
	if e.said != "" {
		raw = e.said
		if x := french.FromFrenchSide(svc, e.said); x != "" {
			text = x
		}
		e.said = ""
	}
	if !e.inReach(svc) {
		return TooFar
	}
	p := e.SidePilot(svc)
	if p.Svc != svc {
		p.Svc, p.Greeted = svc, false
	}
	q := nlu.Parsed{}
	q.Norm = nlu.Normalize(text, p.Accepted(), e.F, &q)
	if q.Callsign != "" {
		p.Callsign = q.Callsign
	}
	e.objected(p, map[bool]string{true: "negative"}[strings.HasPrefix(q.Norm, "negative") || strings.HasPrefix(q.Norm, "disregard")])
	first := !p.Greeted && !(svc == station.Awacs && e.Awacs != "" && strings.Contains(nlu.PlainText(text), strings.ToLower(e.Awacs)))
	p.Contacted, e.SideLast, e.SideAt = true, svc, e.Now()
	if svc != station.Guard && e.PresetTalk(p, q.Norm, text, raw) {
		return ""
	}
	t := nlu.PlainText(text)
	in := nlu.PickOrder(nlu.OrdersOf(svc), t, 0.3)
	if in == "" {
		if x, sure := nlu.Learned.Find(svc, q.Norm); sure {
			in, p.taught = x, nlu.Taught{Norm: q.Norm, In: x, At: e.Now()}
		}
	} else if in != "ack" && in != "ball" {
		defer e.understood(p, in)
	}
	e.weakNote(p, svc)
	defer func() { p.pre = "" }()
	if done, why := e.authHear(p, svc, raw, in, func() { e.HearSide(svc, text) }); done {
		return why
	}
	if r := nlu.Parse(text, p.Accepted(), nil, e.F); (in == "" || station.OwnStation(svc) && nlu.ReInfoAsk.MatchString(r.Norm)) && svc != station.Guard && nlu.InfoAsk[r.Intent] && r.Score >= nlu.SureScore && (r.Request || len(strings.Fields(r.Norm)) < 12) && !(e.Now().Sub(p.LastAt) < 40*time.Second && reDigits.MatchString(r.Norm)) {
		p.misses = 0
		e.act(p, r) // QNH, wind, runway, frequency: every station gives them
		return ""
	}
	if q.Score = 1; in == "" && !(e.Now().Sub(p.LastAt) < 20*time.Second && p.Last != "") {
		q.Score = 0
	}
	p.TalkAt, p.Said = e.Now(), raw
	if in != "ball" && in != "ack" {
		e.Grade(p, p.grade(text, q, "", first))
	}
	if in == "" {
		p.misses++
		e.Miss(p, text, q.Norm)
		e.notGot(p, q.Norm)
		if e.Now().Sub(p.LastAt) < 20*time.Second && p.Last != "" && p.misses < 2 {
			return "" // readback
		}
		if svc == station.Guard {
			return "" // shared frequency: answer only a recognised distress call
		}
		switch svc {
		case station.Jtac:
			e.say(p, "", "", "say again, ready for 9 line, in hot or off")
		case station.Range:
			e.say(p, "", "", "say again, range entry, in hot, off or complete")
		case station.Awacs:
			e.say(p, "", "", "say again, bogey dope, picture, declare or vector")
		default:
			e.say(p, "", "", "say again")
		}
		return ""
	}
	p.misses = 0
	e.did(in)
	switch in {
	case "sayagain":
		if p.Last != "" {
			e.say(p, "", "", "I say again, %s", stripAgain(p.Last))
			return ""
		}
		e.say(p, "", "", "pass your message")
	case "ack":
	case "radiocheck":
		if svc == station.Guard {
			e.guard(p, in)
			return ""
		}
		e.say(p, "", "", "%s", e.readability(p))
	default:
		switch svc {
		case station.Guard:
			if in == "mayday" && reEject.MatchString(t) && !e.lastAt.IsZero() {
				e.markDown(e.lastPos)
			}
			e.guard(p, in)
		case station.Awacs:
			e.awacs(p, in, q.Norm)
		case station.Jtac:
			e.jtac(p, in)
		case station.Range:
			e.rangeCtl(p, in)
		default:
			e.boat(p, in, t)
		}
	}
	return ""
}

func (e *Engine) sideTick() {
	if e.Tr.Own == nil {
		return
	}
	e.lastPos, e.lastAt = e.Tr.Own.Pos, e.Now()
	for _, p := range e.Side {
		if !p.Contacted {
			continue
		}
		quiet := e.Now().Sub(p.LastAt) > 5*time.Second
		switch p.ID {
		case station.Awacs:
			e.alertWatch(p, quiet)
			e.MissionTick(p, quiet)
			e.awacsWatch(p, quiet)
		case station.Boat:
			e.boatWatch(p, quiet)
		case station.Range:
			e.rangeWatch(p, quiet)
		}
	}
}
