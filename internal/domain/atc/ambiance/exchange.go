package ambiance

import (
	"math"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// exchange composes what ATC and another aircraft say when this one changes stage.
type exchange struct {
	*Banter
	p        *model.Pilot // the player
	t        *traffic.Track
	c        *model.ChatState
	was      string // stage before this one
	arr, dep string // runways in use
	k        *model.Talk
	out      []*model.Talk
}

// exchanges gives the conversation of each stage; the others are silent.
var exchanges = map[string]func(*exchange){
	"taxi":    (*exchange).taxi,
	"ready":   (*exchange).ready,
	"hold":    (*exchange).holding,
	"roll":    (*exchange).roll,
	"away":    (*exchange).away,
	"out":     (*exchange).leaving,
	"inbound": (*exchange).inbound,
	"tower":   (*exchange).toTower,
	"pattern": (*exchange).pattern,
	"final":   (*exchange).final,
	"wait":    (*exchange).waiting,
	"around":  (*exchange).around,
	"clear":   (*exchange).vacated,
}

// on opens a conversation with a position.
func (x *exchange) on(svc string, after time.Duration) {
	x.k = &model.Talk{F: x.F, Svc: svc, At: x.Now().Add(after)}
	x.out = append(x.out, x.k)
}

func (x *exchange) add(who, text string, pilot bool, voice int) {
	x.k.Lines = append(x.k.Lines, x.LineOf(x.k.Svc, who, x.c.Call, text, pilot, voice))
}

// seat names the position of the conversation.
func (x *exchange) seat() string { return x.F.Name + " " + station.Names[x.k.Svc] }

// say makes ATC speak.
func (x *exchange) say(text string) {
	q := *x.p
	q.Svc = x.k.Svc
	x.add(x.seat(), x.c.Call+", "+text, false, x.SeatVoice(&q))
}

// pilot makes the aircraft speak.
func (x *exchange) pilot(text string) {
	x.add(x.c.Call, text, true, model.ClearVoices[phrase.Hash(x.c.Call)%len(model.ClearVoices)])
}

// hello is the first call of the aircraft to the position.
func (x *exchange) hello(text string) { x.pilot(x.seat() + ", " + x.c.Call + ", " + text) }

func (x *exchange) freq(svc string) string { return station.Mhz(x.F.Freqs(svc)[:1]) }

func (x *exchange) taxi() {
	x.on(station.Ground, 0)
	hold := x.F.HoldText(x.dep)
	if r := x.F.Route(x.t.Pos, x.dep); r != nil {
		if hold = r.HoldText(x.dep); len(r.Via) > 0 {
			hold += ", via " + geo.List(r.Via)
		}
	}
	x.hello("request taxi")
	x.say("taxi to " + hold + ", " + model.Trim(x.QnhText()))
	x.pilot(hold + ", " + x.c.Call)
}

func (x *exchange) ready() {
	x.on(station.Tower, 0)
	why := x.runwayBlocked(x.p, x.t, x.dep)
	x.hello("holding point runway " + x.dep + ", ready for departure")
	if why != "" {
		x.say("hold short runway " + x.dep + ", " + why)
		x.pilot("holding short runway " + x.dep + ", " + x.c.Call)
		x.c.Stage = "hold"
		return
	}
	x.clearTakeoff(x.dep)
	x.c.Stage, x.c.Rwy = "go", x.dep
}

// holding clears the aircraft that waits at the holding point, once the runway is free.
func (x *exchange) holding() {
	if x.runwayBlocked(x.p, x.t, x.dep) != "" {
		return
	}
	x.on(station.Tower, 0)
	x.clearTakeoff(x.dep)
	x.c.Stage, x.c.Rwy = "go", x.dep
}

func (x *exchange) clearTakeoff(rwy string) {
	x.say("runway " + rwy + ", " + x.WindText() + "cleared for takeoff")
	x.pilot("cleared for takeoff runway " + rwy + ", " + x.c.Call)
}

// roll clears the aircraft that takes off without having asked.
func (x *exchange) roll() {
	rwy := x.dep
	if math.Abs(geo.AngDiff(x.t.Trk, x.F.RwyHdg(rwy))) > 90 {
		rwy = x.F.Other(rwy)
	}
	if x.c.Rwy == rwy {
		return
	}
	x.on(station.Tower, 0)
	x.clearTakeoff(rwy)
}

func (x *exchange) away() {
	x.c.Rwy = ""
	if x.was != "roll" && x.was != "go" {
		return
	}
	x.on(station.Tower, 0)
	x.say("contact " + x.F.Name + " Approach, " + x.freq(station.Approach) + ", good day")
	x.pilot(x.freq(station.Approach) + ", " + x.c.Call)
	x.on(station.Approach, config.Ambiance.ApproachAnswer)
	x.hello("airborne")
	x.say("identified, report leaving the zone")
	x.pilot("wilco, " + x.c.Call)
}

func (x *exchange) leaving() {
	x.on(station.Approach, 0)
	x.hello("leaving the zone")
	x.say("frequency change approved, good day")
	x.pilot("good day, " + x.c.Call)
}

func (x *exchange) inbound() {
	x.on(station.Approach, 0)
	at := x.t.Pos.Sub(x.F.Center())
	x.hello(phrase.Miles(at.Len()) + " " + phrase.Cardinal(at.Hdg()) + ", inbound for landing")
	x.say("identified, runway " + x.arr + " in use, " + model.Trim(x.QnhText()))
	x.pilot("runway " + x.arr + ", " + x.c.Call)
}

func (x *exchange) toTower() {
	x.on(station.Approach, 0)
	x.say("contact " + x.F.Name + " Tower, " + x.freq(station.Tower) + ", good day")
	x.pilot(x.freq(station.Tower) + ", " + x.c.Call)
}

func (x *exchange) pattern() {
	x.on(station.Tower, 0)
	rwy := x.legRwy(x.t, "downwind")
	x.hello("downwind runway " + rwy)
	x.say("report final runway " + rwy)
	x.pilot("wilco, " + x.c.Call)
}

func (x *exchange) final() {
	x.on(station.Tower, 0)
	rwy := x.legRwy(x.t, "final")
	why := x.runwayBlocked(x.p, x.t, "")
	_, d := x.t.Leg(x.F, rwy)
	x.hello(strings.Replace(phrase.Miles(d), "miles", "mile", 1) + " final runway " + rwy)
	if why != "" {
		x.say("continue approach runway " + rwy + ", " + why)
		x.pilot("continue approach, " + x.c.Call)
		x.c.Stage = "wait"
		return
	}
	x.clearLanding(rwy)
}

// waiting clears the aircraft that was told to continue, once the runway is free.
func (x *exchange) waiting() {
	rwy := x.legRwy(x.t, "final")
	if x.runwayBlocked(x.p, x.t, "") != "" || rwy == "" {
		return
	}
	x.on(station.Tower, 0)
	x.clearLanding(rwy)
}

func (x *exchange) clearLanding(rwy string) {
	x.say("runway " + rwy + ", " + x.WindText() + "cleared to land")
	x.pilot("cleared to land runway " + rwy + ", " + x.c.Call)
	x.c.Stage = "final"
}

func (x *exchange) around() {
	x.on(station.Tower, 0)
	x.pilot(x.c.Call + ", going around")
	x.say("report downwind")
	x.pilot("wilco, " + x.c.Call)
}

func (x *exchange) vacated() {
	x.on(station.Ground, 0)
	via := ""
	if r := x.F.RouteTo(x.t.Pos, x.F.Parking); r != nil && len(r.Via) > 0 {
		via = " via " + geo.List(r.Via)
	}
	x.hello("runway vacated")
	x.say("taxi to parking" + via)
	x.pilot("taxi to parking" + via + ", " + x.c.Call)
	x.c.Still = time.Time{}
}
