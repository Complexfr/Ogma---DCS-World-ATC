// Package ambiance plays what the pilot only hears or suffers: other aircraft, surprises.
package ambiance

import (
	"math"
	"slices"
	"strings"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Banter is the radio traffic of the other aircraft.
type Banter struct {
	*desk.Desk

	iaLines []model.Line
	Talks   []*model.Talk               // made-up exchanges, to be played on the radio
	chat    map[string]*model.ChatState // radio chatter
}

// VoiceOf returns the voice of a position; negative, it is French.
func (e *Banter) VoiceOf(p *model.Pilot) int {
	if p != nil && e.SpeaksFrench(p.Svc) {
		return -1 - e.SeatVoice(p)%6
	}
	return e.SeatVoice(p)
}

var chatCalls = []string{"Enfield", "Springfield", "Uzi", "Dodge", "Ford", "Chevy", "Pontiac", "Hawk", "Viper", "Jedi"}

// chatCall returns an aircraft's callsign: the DCS one if it can be pronounced,
// otherwise a stable callsign derived from its identifier.
func (e *Banter) chatCall(t *traffic.Track) string {
	if c := desk.LearnCall(t.Pilot); c != "" {
		return c
	}
	h := phrase.Hash(t.ID)
	own := ""
	if p := e.Pilots["own"]; p != nil {
		own = strings.ToLower(p.Callsign)
	}
	for i := range chatCalls {
		n := chatCalls[(h+i)%len(chatCalls)]
		if own == "" || !strings.HasPrefix(own, strings.ToLower(n)) {
			return n + " " + string(rune('1'+h/16%8)) + "-" + string(rune('1'+h/256%4))
		}
	}
	return "Enfield 1-1"
}

// Chatter composes ATC's exchanges with the airfield's other aircraft, from what
// they are really doing. skip leaves out the players' aircraft, who speak for
// themselves; idle keeps only the orders given to AI aircraft.
func (e *Banter) Chatter(idle bool, skip func(*traffic.Track) bool) (out []*model.Talk) {
	now := e.Now()
	if e.chat == nil {
		e.chat = map[string]*model.ChatState{}
	}
	for id, c := range e.chat {
		if now.Sub(c.At) > 5*time.Minute && e.Tr.Others[id] == nil {
			delete(e.chat, id)
		}
	}
	p := e.Pilots["own"]
	if p == nil {
		return
	}
	if len(e.iaLines) > 0 {
		out = append(out, &model.Talk{F: e.F, Svc: station.Tower, Lines: e.iaLines, At: now})
		e.iaLines = nil
	}
	out, e.Talks = append(out, e.Talks...), nil
	if idle {
		return
	}
	for _, t := range e.Others(p) {
		if model.Helo(t.Type) || e.SideOf(t) == "hostile" || skip != nil && skip(t) || t.Pos.Sub(e.F.Center()).Len() > 30*geo.Nm {
			continue
		}
		c := e.chat[t.ID]
		if c == nil {
			c = &model.ChatState{Call: e.chatCall(t), Parked: t.Pos}
			e.chat[t.ID] = c
		}
		out = append(out, e.chatOf(p, t, c)...)
	}
	return
}

// chatOf returns the exchanges called for by what an aircraft has just done.
func (e *Banter) chatOf(p *model.Pilot, t *traffic.Track, c *model.ChatState) (out []*model.Talk) {
	now := e.Now()
	first := !c.Seen
	c.Seen = true
	stage := e.chatStage(t, c)
	if stage == "" || stage == c.Stage && stage != "wait" && stage != "hold" {
		return
	}
	was := c.Stage
	c.Stage, c.At = stage, now
	if first && stage != "final" && stage != "inbound" {
		return // already in this state when we arrived
	}
	arr, dep := e.Runways()
	var k *model.Talk
	on := func(svc string, after time.Duration) {
		k = &model.Talk{F: e.F, Svc: svc, At: now.Add(after)}
		out = append(out, k)
	}
	add := func(who, text string, pilot bool, voice int) {
		k.Lines = append(k.Lines, e.LineOf(k.Svc, who, c.Call, text, pilot, voice))
	}
	name := func() string { return e.F.Name + " " + station.Names[k.Svc] }
	say := func(text string) {
		q := *p
		q.Svc = k.Svc
		add(name(), c.Call+", "+text, false, e.SeatVoice(&q))
	}
	pilot := func(text string) {
		add(c.Call, text, true, model.ClearVoices[phrase.Hash(c.Call)%len(model.ClearVoices)])
	}
	hello := func(text string) { pilot(name() + ", " + c.Call + ", " + text) }
	freq := func(svc string) string { return station.Mhz(e.F.Freqs(svc)[:1]) }

	switch stage {
	case "taxi":
		on(station.Ground, 0)
		hold := e.F.HoldText(dep)
		if r := e.F.Route(t.Pos, dep); r != nil {
			if hold = r.HoldText(dep); len(r.Via) > 0 {
				hold += ", via " + geo.List(r.Via)
			}
		}
		hello("request taxi")
		say("taxi to " + hold + ", " + model.Trim(e.QnhText()))
		pilot(hold + ", " + c.Call)
	case "ready", "hold":
		on(station.Tower, 0)
		why := e.runwayBlocked(p, t, dep)
		if stage == "ready" {
			hello("holding point runway " + dep + ", ready for departure")
			if why != "" {
				say("hold short runway " + dep + ", " + why)
				pilot("holding short runway " + dep + ", " + c.Call)
				c.Stage = "hold"
				return
			}
		} else if why != "" {
			return nil
		}
		say("runway " + dep + ", " + e.WindText() + "cleared for takeoff")
		pilot("cleared for takeoff runway " + dep + ", " + c.Call)
		c.Stage, c.Rwy = "go", dep
	case "roll":
		rwy := dep
		if math.Abs(geo.AngDiff(t.Trk, e.F.RwyHdg(rwy))) > 90 {
			rwy = e.F.Other(rwy)
		}
		if c.Rwy == rwy {
			return
		}
		on(station.Tower, 0)
		say("runway " + rwy + ", " + e.WindText() + "cleared for takeoff")
		pilot("cleared for takeoff runway " + rwy + ", " + c.Call)
	case "away":
		c.Rwy = ""
		if was != "roll" && was != "go" {
			return
		}
		on(station.Tower, 0)
		say("contact " + e.F.Name + " Approach, " + freq(station.Approach) + ", good day")
		pilot(freq(station.Approach) + ", " + c.Call)
		on(station.Approach, 12*time.Second)
		hello("airborne")
		say("identified, report leaving the zone")
		pilot("wilco, " + c.Call)
	case "out":
		on(station.Approach, 0)
		hello("leaving the zone")
		say("frequency change approved, good day")
		pilot("good day, " + c.Call)
	case "inbound":
		on(station.Approach, 0)
		at := t.Pos.Sub(e.F.Center())
		hello(phrase.Miles(at.Len()) + " " + phrase.Cardinal(at.Hdg()) + ", inbound for landing")
		say("identified, runway " + arr + " in use, " + model.Trim(e.QnhText()))
		pilot("runway " + arr + ", " + c.Call)
	case "tower":
		on(station.Approach, 0)
		say("contact " + e.F.Name + " Tower, " + freq(station.Tower) + ", good day")
		pilot(freq(station.Tower) + ", " + c.Call)
	case "pattern":
		on(station.Tower, 0)
		rwy := e.legRwy(t, "downwind")
		hello("downwind runway " + rwy)
		say("report final runway " + rwy)
		pilot("wilco, " + c.Call)
	case "final", "wait":
		on(station.Tower, 0)
		rwy := e.legRwy(t, "final")
		why := e.runwayBlocked(p, t, "")
		if stage == "wait" && (why != "" || rwy == "") {
			return nil
		}
		if stage == "final" {
			_, d := t.Leg(e.F, rwy)
			hello(strings.Replace(phrase.Miles(d), "miles", "mile", 1) + " final runway " + rwy)
			if why != "" {
				say("continue approach runway " + rwy + ", " + why)
				pilot("continue approach, " + c.Call)
				c.Stage = "wait"
				return
			}
		}
		say("runway " + rwy + ", " + e.WindText() + "cleared to land")
		pilot("cleared to land runway " + rwy + ", " + c.Call)
		c.Stage = "final"
	case "around":
		on(station.Tower, 0)
		pilot(c.Call + ", going around")
		say("report downwind")
		pilot("wilco, " + c.Call)
	case "clear":
		on(station.Ground, 0)
		via := ""
		if r := e.F.RouteTo(t.Pos, e.F.Parking); r != nil && len(r.Via) > 0 {
			via = " via " + geo.List(r.Via)
		}
		hello("runway vacated")
		say("taxi to parking" + via)
		pilot("taxi to parking" + via + ", " + c.Call)
		c.Still = time.Time{}
	}
	return
}

// LineOf puts a phrase in the position's language.
func (e *Banter) LineOf(svc, who, call, text string, pilot bool, voice int) model.Line {
	if e.SpeaksFrench(svc) {
		if voice = -1 - voice%6; pilot {
			text = french.FrSay(text, call) + "."
		} else {
			who, text = french.FrWordsOf(who), e.InFrench(svc, text, call)
		}
	}
	return model.Line{Who: who, Text: text, Pilot: pilot, Voice: voice}
}

// legRwy returns the runway whose leg the aircraft is flying.
func (e *Banter) legRwy(t *traffic.Track, leg string) string {
	arr, _ := e.Runways()
	for _, r := range []string{arr, e.F.Other(arr)} {
		if l, _ := t.Leg(e.F, r); l == leg {
			return r
		}
	}
	return ""
}

// runwayBlocked says why an aircraft must wait. dep: takeoff runway, empty for a
// landing aircraft.
func (e *Banter) runwayBlocked(p *model.Pilot, t *traffic.Track, dep string) string {
	if e.runwayTaken(p, t) {
		return "traffic on the runway"
	}
	if dep == "" {
		return ""
	}
	l := e.Others(p)
	if o := e.Track(p); o != nil {
		l = append(l, o)
	}
	for _, x := range l {
		if leg, d := x.Leg(e.F, dep); x.ID != t.ID && leg == "final" && d < 3*geo.Nm {
			return "traffic on final"
		}
	}
	return ""
}

// runwayTaken says whether the runway is promised to another aircraft, the player included.
func (e *Banter) runwayTaken(p *model.Pilot, t *traffic.Track) bool {
	o := e.Track(p)
	if o != nil && (o.OnRunway(e.F) || p.Phase == model.PhTakeoff && o.Ground || p.Phase == model.PhLineup) {
		return true
	}
	for _, x := range e.Others(p) {
		if x.ID != t.ID && x.OnRunway(e.F) {
			return true
		}
	}
	return false
}

// chatStage sums up what an aircraft is doing; "": nothing to say.
func (e *Banter) chatStage(t *traffic.Track, c *model.ChatState) string {
	onRwy, center := t.OnRunway(e.F), e.F.Center()
	dist := t.Pos.Sub(center).Len()
	in := func(l ...string) bool { return slices.Contains(l, c.Stage) }
	if t.Ground {
		if t.GS > 1 {
			c.Still = time.Time{}
		} else if c.Still.IsZero() {
			c.Still = e.Now()
		}
		if in("clear", "out") && !c.Still.IsZero() && e.Now().Sub(c.Still) > 3*time.Minute {
			c.Stage, c.Parked, c.Rwy = "", t.Pos, "" // parked: another flight can follow
		}
		off := math.Abs(geo.AngDiff(t.Trk, e.F.Course))
		_, dep := e.Runways()
		d, a := e.F.Rel(dep, t.Pos)
		moved := t.Pos.Sub(c.Parked).Len()
		switch {
		case onRwy && in("final", "wait", "landed", "around", "tower", "inbound", "pattern"):
			return "landed"
		case onRwy && t.GS > 15 && min(off, 180-off) < 30 && !in("clear"):
			return "roll"
		case onRwy:
			return ""
		case in("landed"):
			return "clear"
		case in("hold"):
			return "hold"
		case in("taxi") && math.Abs(a) < 260 && math.Abs(d) < 300 && moved > 60:
			return "ready"
		case in("") && t.GS > 6 && moved > 30 && math.Abs(a) >= 150:
			return "taxi"
		}
		return ""
	}
	agl, land := t.Agl(e.F), t.VS < 300 && t.GS < 260
	switch {
	case in("roll", "go", "landed") && agl > 500:
		return "away"
	case in("final", "wait") && t.VS > 700 && agl > 150 && t.GS > 90:
		return "around"
	case in("wait"):
		return "wait"
	case in("roll", "go", "landed", "final"):
		return ""
	}
	if r := e.legRwy(t, "final"); r != "" && land {
		if _, d := t.Leg(e.F, r); d < 5*geo.Nm && d > 0.7*geo.Nm {
			return "final"
		}
	}
	home := math.Abs(geo.AngDiff(t.Trk, center.Sub(t.Pos).Hdg()))
	switch {
	case in("inbound") && dist < 10*geo.Nm && home < 60:
		return "tower"
	case in("away", "around") && agl < 3000 && t.GS < 300 && dist < 7*geo.Nm && math.Abs(t.VS) < 500 && e.legRwy(t, "downwind") != "":
		return "pattern"
	case in("away") && dist > 18*geo.Nm && home > 90:
		return "out"
	case (in("", "out") || in("away") && t.VS < -300) && dist > 10*geo.Nm && dist < 28*geo.Nm && home < 30 && t.GS < 420 && (t.VS < -300 || agl < 6000) && t.VS < 300:
		return "inbound"
	}
	return ""
}

// ---- Application side ----------------------------------------------------

const talkLife = 40 * time.Second // beyond this, the exchange no longer makes sense

// Talks queues the new exchanges and removes the old ones.
func Talks(l, more []*model.Talk, now time.Time) []*model.Talk {
	return slices.DeleteFunc(append(l, more...), func(k *model.Talk) bool {
		return !k.Busy && (len(k.Lines) == 0 || now.Sub(k.At) > talkLife)
	})
}

// InTalk says whether the player has just been talking with this position.
func (e *Banter) InTalk(svc string, now time.Time) bool {
	p := e.Pilots["own"]
	return p != nil && (p.Svc == svc || p.Svc == "" && svc == station.Tower) && (now.Sub(p.LastAt) < 6*time.Second || now.Sub(p.TalkAt) < 6*time.Second)
}
