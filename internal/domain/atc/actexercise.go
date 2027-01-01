package atc

import (
	"fmt"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/civil"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// ---- Exercises and unusual approaches --------------------------------------------

var reSide = phrase.RegexpMust(`\b(?:left|right)\b`)

// grounded answers a request that only makes sense in flight. True if it is refused.
func (e *Engine) grounded(r *request) bool {
	if r.ground {
		e.Say(r.p, "", "", "you appear to be on the ground")
	}
	return r.ground
}

// height is an altitude above the airfield, rounded.
func (e *Engine) height(ft float64) int { return phrase.Round(e.F.ElevFt+ft, 100) }

func (e *Engine) failAfterTakeoff(r *request) {
	e.Say(r.p, "", "", "simulated engine failure after departure approved, report complete")
}

func (e *Engine) lowCircuit(r *request) {
	p := r.p
	if r.ground {
		p.Pre += "low level circuit approved, " + fmt.Sprintf("%d feet, ", e.height(config.Circuit.LowHeight))
		e.circuits(r)
		return
	}
	e.SetArr(p, r.q)
	p.StopIFR(true)
	p.Phase, p.Circuits, p.Vector = model.PhPattern, true, false
	e.Say(p, "join", p.Rwy, "low level circuit approved, %d feet, %s-hand circuit runway %s, report downwind", e.height(config.Circuit.LowHeight), geo.SideWord(e.F.PatternSide(p.Rwy)), p.Rwy)
}

// carrierPractice: landings as on a carrier, on a runway. The heights are those of the boat.
func (e *Engine) carrierPractice(r *request) {
	p := r.p
	if e.grounded(r) {
		return
	}
	e.SetArr(p, r.q)
	p.StopIFR(true)
	p.Phase, p.Overhead, p.Circuits, p.Kind, p.Vector = model.PhInbound, true, true, "tg", false
	e.Say(p, "join", p.Rwy, "simulated carrier landings approved runway %s, %s%sbreak %d feet, downwind %d feet, report initial", p.Rwy, e.WindText(), e.QnhText(), e.height(config.Circuit.DeckBreak), e.height(config.Circuit.DeckDownwind))
}

// rodeo: radar approaches one after the other, each ending with a low pass.
func (e *Engine) rodeo(r *request) {
	if e.grounded(r) {
		return
	}
	if !strings.Contains(r.q.Norm, "ils") {
		r.q.Norm += " radar "
	}
	r.q.Intent, r.q.Kind = "ifr", "low"
	r.p.Pre += "successive approaches approved, "
	e.Instruments.WantIFR(r.p, r.q)
}

// beacons: approaches flown on the pilot's own navigation, and the beacon they need.
var beacons = []struct{ word, key, name string }{
	{"tacan", "t", "TACAN"}, {"vor", "v", "V O R"}, {"ndb", "n", "N D B"}, {"rnav", "", "R NAV"}, {"rnp", "", "R NAV"},
}

// beaconApproach clears an approach on a beacon of the airfield, without vectors: no chart is
// published in DCS, so ATC gives the final course.
func (e *Engine) beaconApproach(r *request) {
	p := r.p
	if e.grounded(r) {
		return
	}
	for _, b := range beacons {
		if !strings.Contains(r.q.Norm, b.word+" approach") {
			continue
		}
		at := e.F.Nav[b.key]
		if b.key != "" && at == "" {
			e.Say(p, "", "", "no %s at %s, say your intentions", b.name, e.F.Name)
			return
		}
		switch b.key {
		case "t":
			at = ", channel " + strings.TrimSuffix(at, "X") + " X-ray"
		case "v", "n":
			at = ", frequency " + at
		}
		e.SetArr(p, r.q)
		p.StopIFR(true)
		p.Phase, p.Via, p.Kind, p.Vector, p.Overhead = model.PhInbound, "", phrase.Or(r.q.Kind, "stop"), false, false
		e.Say(p, "join", p.Rwy, "cleared %s approach runway %s%s, final course %s, own navigation and terrain separation, %sreport %.0f mile final", b.name, p.Rwy, at, e.Mag(e.F.RwyHdg(p.Rwy)), e.QnhText(), config.Circuit.Final/geo.Nm)
		return
	}
}

// circling: an ILS approach to one end, then a visual circuit to land on the other.
func (e *Engine) circling(r *request) {
	p := r.p
	if e.grounded(r) {
		return
	}
	e.SetArr(p, r.q)
	land := p.Rwy
	app := e.F.Other(land)
	if e.F.ILS(app) == "" {
		e.Say(p, "", "", "unable circling, I L S not available runway %s, say your intentions", app)
		return
	}
	p.Pre += "circling to runway " + land + ", "
	e.Instruments.WantIFR(p, nlu.Parsed{Intent: "ifr", Norm: "request ils approach", Request: true, Runway: app})
	if p.CircleTo = ""; p.IFR.App != "" {
		p.CircleTo = land
	}
}

// breaksToCircle: the pilot leaves the final to circle to the other runway.
func (e *Engine) breaksToCircle(r *request) bool {
	p := r.p
	if p.CircleTo == "" || r.ground {
		return false
	}
	p.Rwy, p.CircleTo = p.CircleTo, ""
	p.StopIFR(true)
	p.Phase, p.Vector = model.PhPattern, false
	e.Say(p, "join", p.Rwy, "roger, circle to runway %s, report final", p.Rwy)
	return true
}

func (e *Engine) longDownwind(r *request) {
	if e.grounded(r) {
		return
	}
	e.Say(r.p, "", "", "extended downwind approved, report base")
}

var reBlock = phrase.RegexpMust(`\b(?:between|from|block) (.+?) (?:and|to) (.+)$`)

// block reads two levels, "between 5000 and 10000 feet": the unit may be said only once.
func block(n string) (lo, hi int) {
	m := reBlock.FindStringSubmatch(n)
	if m == nil {
		return 0, 0
	}
	read := func(s, other string) int {
		for _, x := range []string{s, "flight level " + s, s + " feet", s + " thousand"} {
			if strings.HasPrefix(x, "flight level") && !strings.Contains(other, "level") {
				continue
			}
			if v := civil.LevelOf(x); v > 0 {
				return v
			}
		}
		return 0
	}
	lo, hi = read(m[1], m[2]), read(m[2], m[1])
	return min(lo, hi), max(lo, hi)
}

// workArea lets a flight manoeuvre where it is, between two levels.
func (e *Engine) workArea(r *request) {
	p, o := r.p, r.o
	if r.ground {
		e.Say(p, "", "", "roger, request again when airborne")
		return
	}
	lo, hi := block(r.q.Norm)
	where := ""
	if o != nil {
		if low := e.Lowest(o); lo > 0 && lo < low {
			lo = low
		}
	}
	if lo > 0 && hi > lo {
		where = fmt.Sprintf("between %s and %s, ", e.Lvl(lo), e.Lvl(hi))
	}
	p.Vector = false
	e.Say(p, "", "", "work approved, %sown separation, %sreport operations complete%s", where, e.QnhText(), e.TrafficTail(p))
}

// emergencyDescent gives way at once, and the lowest safe altitude.
func (e *Engine) emergencyDescent(r *request) {
	if e.grounded(r) {
		return
	}
	r.p.Vector = false
	pan, land := "", ""
	if r.q.Pan {
		pan, land = "roger pan pan, ", "priority landing available, "
	}
	if r.o == nil {
		e.Say(r.p, "", "", "%semergency descent approved, own terrain separation, %s%ssay your intentions", pan, e.QnhText(), land)
		return
	}
	e.Say(r.p, "", "", "%semergency descent approved, minimum %s, %s%ssay your intentions%s", pan, e.SafeLvl(e.Lowest(r.o)), e.QnhText(), land, e.TrafficTail(r.p))
}
