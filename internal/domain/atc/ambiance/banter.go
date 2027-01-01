// Package ambiance plays what the pilot only hears or suffers: other aircraft, surprises.
package ambiance

import (
	"math"
	"slices"
	"strings"
	"time"

	"ogma/internal/config"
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
		if now.Sub(c.At) > config.Ambiance.ForgetAircraft && e.Tr.Others[id] == nil {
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
		if t.Kind().Helicopter || e.SideOf(t) == "hostile" || skip != nil && skip(t) || t.Pos.Sub(e.F.Center()).Len() > config.Ambiance.Around {
			continue
		}
		c := e.chat[t.ID]
		if c == nil {
			c = &model.ChatState{Call: e.chatCall(t)}
			c.Lat, c.Lon = e.F.Geo(t.Pos)
			e.chat[t.ID] = c
		}
		out = append(out, e.chatOf(p, t, c)...)
	}
	return
}

// chatOf returns the exchanges called for by what an aircraft has just done.
func (e *Banter) chatOf(p *model.Pilot, t *traffic.Track, c *model.ChatState) []*model.Talk {
	now := e.Now()
	first := !c.Seen
	c.Seen = true
	stage := e.chatStage(t, c)
	if stage == "" || stage == c.Stage && stage != "wait" && stage != "hold" {
		return nil
	}
	was := c.Stage
	c.Stage, c.At = stage, now
	if first && stage != "final" && stage != "inbound" {
		return nil // already in this state when we arrived
	}
	arr, dep := e.Runways()
	x := &exchange{Banter: e, p: p, t: t, c: c, was: was, arr: arr, dep: dep}
	if talk := exchanges[stage]; talk != nil {
		talk(x)
	}
	return x.out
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
		if leg, d := x.Leg(e.F, dep); x.ID != t.ID && leg == "final" && d < config.Ambiance.ShortFinal {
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
	if t.Ground {
		e.parked(t, c)
		return e.groundStage(t, c)
	}
	agl := t.Agl(e.F)
	if stage, known := climbStage(t, c, agl); known {
		return stage
	}
	if r := e.legRwy(t, "final"); r != "" && t.VS < 300 && t.GS < 260 {
		if _, d := t.Leg(e.F, r); d < config.Ambiance.FinalCall && d > config.Ambiance.FinalCallEnd {
			return "final"
		}
	}
	return e.cruiseStage(t, c, agl)
}

// stageIn says whether the last known stage of an aircraft is one of these.
func stageIn(c *model.ChatState, l ...string) bool { return slices.Contains(l, c.Stage) }

// parked times how long an aircraft has been still, and forgets the flight of one that
// has stayed parked: another flight can follow.
func (e *Banter) parked(t *traffic.Track, c *model.ChatState) {
	if t.GS > 1 {
		c.Still = time.Time{}
	} else if c.Still.IsZero() {
		c.Still = e.Now()
	}
	if stageIn(c, "clear", "out") && !c.Still.IsZero() && e.Now().Sub(c.Still) > config.Ambiance.ParkedAfter {
		c.Stage, c.Rwy = "", ""
		c.Lat, c.Lon = e.F.Geo(t.Pos)
	}
}

// groundStage is chatStage for an aircraft on the ground.
func (e *Banter) groundStage(t *traffic.Track, c *model.ChatState) string {
	onRwy := t.OnRunway(e.F)
	_, dep := e.Runways()
	if onRwy {
		return e.runwayStage(t, c)
	}
	d, a := e.F.Rel(dep, t.Pos)
	moved := t.Pos.Sub(e.F.Local(c.Lat, c.Lon)).Len()
	switch {
	case stageIn(c, "landed"):
		return "clear"
	case stageIn(c, "hold"):
		return "hold"
	case stageIn(c, "taxi") && math.Abs(a) < 260 && math.Abs(d) < 300 && moved > 60:
		return "ready"
	case stageIn(c, "") && t.GS > 6 && moved > 30 && math.Abs(a) >= 150:
		return "taxi"
	}
	return ""
}

// runwayStage is chatStage for an aircraft on the runway.
func (e *Banter) runwayStage(t *traffic.Track, c *model.ChatState) string {
	off := math.Abs(geo.AngDiff(t.Trk, e.F.Course))
	switch {
	case stageIn(c, "final", "wait", "landed", "around", "tower", "inbound", "pattern"):
		return "landed"
	case t.GS > 15 && min(off, 180-off) < 30 && !stageIn(c, "clear"):
		return "roll"
	}
	return ""
}

// climbStage is chatStage just after a takeoff, or during a landing and its go-around;
// false if the aircraft is doing neither.
func climbStage(t *traffic.Track, c *model.ChatState, agl float64) (string, bool) {
	switch {
	case stageIn(c, "roll", "go", "landed") && agl > 500:
		return "away", true
	case stageIn(c, "final", "wait") && t.VS > 700 && agl > 150 && t.GS > 90:
		return "around", true
	case stageIn(c, "wait"):
		return "wait", true
	}
	return "", stageIn(c, "roll", "go", "landed", "final")
}

// cruiseStage is chatStage for an aircraft in flight around the airfield.
func (e *Banter) cruiseStage(t *traffic.Track, c *model.ChatState, agl float64) string {
	in := e.F.Center().Sub(t.Pos)
	dist, home := in.Len(), math.Abs(geo.AngDiff(t.Trk, in.Hdg()))
	switch {
	case stageIn(c, "inbound") && dist < config.Ambiance.ToTower && home < 60:
		return "tower"
	case stageIn(c, "away", "around") && dist < config.Ambiance.PatternWithin && slowAndLow(t, agl) && e.legRwy(t, "downwind") != "":
		return "pattern"
	case stageIn(c, "away") && dist > config.Ambiance.LeaveArea && home > 90:
		return "out"
	case dist > config.Ambiance.ArrivalFrom && dist < config.Ambiance.ArrivalTo && home < 30 && comingDown(t, c, agl):
		return "inbound"
	}
	return ""
}

// slowAndLow says whether an aircraft flies as in a traffic pattern.
func slowAndLow(t *traffic.Track, agl float64) bool {
	return agl < 3000 && t.GS < 300 && math.Abs(t.VS) < 500
}

// comingDown says whether an aircraft can be on its way to land here: a new one, or one
// that left and descends again.
func comingDown(t *traffic.Track, c *model.ChatState, agl float64) bool {
	back := stageIn(c, "", "out") || stageIn(c, "away") && t.VS < -300
	return back && t.GS < 420 && (t.VS < -300 || agl < 6000) && t.VS < 300
}

// ---- Application side ----------------------------------------------------

// Talks queues the new exchanges and removes the old ones.
func Talks(l, more []*model.Talk, now time.Time) []*model.Talk {
	return slices.DeleteFunc(append(l, more...), func(k *model.Talk) bool {
		return !k.Busy && (len(k.Lines) == 0 || now.Sub(k.At) > config.Ambiance.TalkLife)
	})
}

// InTalk says whether the player has just been talking with this position.
func (e *Banter) InTalk(svc string, now time.Time) bool {
	p := e.Pilots["own"]
	return p != nil && (p.Svc == svc || p.Svc == "" && svc == station.Tower) && (now.Sub(p.LastAt) < config.Ambiance.PlayerTalking || now.Sub(p.TalkAt) < config.Ambiance.PlayerTalking)
}
