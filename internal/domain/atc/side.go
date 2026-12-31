package atc

import (
	"strings"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

// Addressed tells which station without an airfield a message is for, when
// frequencies do not count.
func (e *Engine) Addressed(text string) string {
	if geo.SideFreqs[e.F.Map] == nil {
		return ""
	}
	t := nlu.PlainText(text)
	if e.Said != "" {
		if x := french.FromFrenchSide(station.Awacs, e.Said); x != "" {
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
	case tactical.ReJtac.MatchString(head):
		return station.Jtac
	case tactical.ReRange.MatchString(head):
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
	if e.Said != "" && e.SideLast != "" {
		if x := french.FromFrenchSide(e.SideLast, e.Said); x != "" {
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

func (e *Engine) HearSide(svc, text string) string {
	if !station.OwnStation(svc) && e.Ship() == nil {
		return "aucun porte-avions visible dans cette mission"
	}
	raw := text
	if e.Said != "" {
		raw = e.Said
		if x := french.FromFrenchSide(svc, e.Said); x != "" {
			text = x
		}
		e.Said = ""
	}
	if !e.InReach(svc) {
		return desk.TooFar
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
	e.Objected(p, map[bool]string{true: "negative"}[strings.HasPrefix(q.Norm, "negative") || strings.HasPrefix(q.Norm, "disregard")])
	first := !p.Greeted && !(svc == station.Awacs && e.Awacs != "" && strings.Contains(nlu.PlainText(text), strings.ToLower(e.Awacs)))
	p.Contacted, e.SideLast, e.SideAt = true, svc, e.Now()
	if svc != station.Guard && e.PresetTalk(p, q.Norm, text, raw) {
		return ""
	}
	t := nlu.PlainText(text)
	in := nlu.PickOrder(nlu.OrdersOf(svc), t, 0.3)
	if in == "" {
		if x, sure := nlu.Learned.Find(svc, q.Norm); sure {
			in, p.Taught = x, nlu.Taught{Norm: q.Norm, In: x, At: e.Now()}
		}
	} else if in != "ack" && in != "ball" {
		defer e.Understood(p, in)
	}
	e.WeakNote(p, svc)
	defer func() { p.Pre = "" }()
	if done, why := e.Codes.AuthHear(p, svc, raw, in, func() { e.HearSide(svc, text) }); done {
		return why
	}
	if r := nlu.Parse(text, p.Accepted(), nil, e.F); (in == "" || station.OwnStation(svc) && nlu.ReInfoAsk.MatchString(r.Norm)) && svc != station.Guard && nlu.InfoAsk[r.Intent] && r.Score >= nlu.SureScore && (r.Request || len(strings.Fields(r.Norm)) < 12) && !(e.Now().Sub(p.LastAt) < 40*time.Second && reDigits.MatchString(r.Norm)) {
		p.Misses = 0
		e.act(p, r) // QNH, wind, runway, frequency: every station gives them
		return ""
	}
	if q.Score = 1; in == "" && !(e.Now().Sub(p.LastAt) < 20*time.Second && p.Last != "") {
		q.Score = 0
	}
	p.TalkAt, p.Said = e.Now(), raw
	if in != "ball" && in != "ack" {
		e.Grade(p, p.Grade(text, q, "", first))
	}
	if in == "" {
		p.Misses++
		e.Miss(p, text, q.Norm)
		e.NotGot(p, q.Norm)
		if e.Now().Sub(p.LastAt) < 20*time.Second && p.Last != "" && p.Misses < 2 {
			return "" // readback
		}
		if svc == station.Guard {
			return "" // shared frequency: answer only a recognised distress call
		}
		switch svc {
		case station.Jtac:
			e.Say(p, "", "", "say again, ready for 9 line, in hot or off")
		case station.Range:
			e.Say(p, "", "", "say again, range entry, in hot, off or complete")
		case station.Awacs:
			e.Say(p, "", "", "say again, bogey dope, picture, declare or vector")
		default:
			e.Say(p, "", "", "say again")
		}
		return ""
	}
	p.Misses = 0
	e.MarkDid(in)
	switch in {
	case "sayagain":
		if p.Last != "" {
			e.Say(p, "", "", "I say again, %s", model.StripAgain(p.Last))
			return ""
		}
		e.Say(p, "", "", "pass your message")
	case "ack":
	case "radiocheck":
		if svc == station.Guard {
			e.guard(p, in)
			return ""
		}
		e.Say(p, "", "", "%s", e.Readability(p))
	default:
		switch svc {
		case station.Guard:
			if in == "mayday" && tactical.ReEject.MatchString(t) && !e.lastAt.IsZero() {
				e.Ranges.MarkDown(e.LastPos)
			}
			e.guard(p, in)
		case station.Awacs:
			e.AwacsDesk.Answer(p, in, q.Norm)
		case station.Jtac:
			e.Ranges.Jtac(p, in)
		case station.Range:
			e.Ranges.RangeCtl(p, in)
		default:
			e.Carrier.Boat(p, in, t)
		}
	}
	return ""
}

func (e *Engine) sideTick() {
	if e.Tr.Own == nil {
		return
	}
	e.LastPos, e.lastAt = e.Tr.Own.Pos, e.Now()
	for _, p := range e.Side {
		if !p.Contacted {
			continue
		}
		quiet := e.Now().Sub(p.LastAt) > 5*time.Second
		switch p.ID {
		case station.Awacs:
			e.Ranges.AlertWatch(p, quiet)
			e.Tasks.MissionTick(p, quiet)
			e.AwacsDesk.AwacsWatch(p, quiet)
		case station.Boat:
			e.Carrier.BoatWatch(p, quiet)
		case station.Range:
			e.Ranges.RangeWatch(p, quiet)
		}
	}
}
