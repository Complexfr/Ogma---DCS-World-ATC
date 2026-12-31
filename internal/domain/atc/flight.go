package atc

import (
	"fmt"
	"math"
	"sort"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// ---- Formation ---------------------------------------------------------------

// Wingmen recognises the announced wingmen: same type, closest to the leader,
// within 1.5 miles in flight or 400 m on the ground. After taking off one behind
// the other, they have a few minutes to join up.
func (e *Engine) Wingmen(p *Pilot) map[string]bool {
	o := e.track(p)
	if p.Flight < 2 || p.Split || o == nil {
		return nil
	}
	lim := 1.5 * geo.Nm
	if o.Ground {
		lim = 400
	}
	var l []*traffic.Track
	for _, t := range e.Tr.List() {
		r, h := lim, 2500.0
		if now := e.Now(); !o.Ground && now.Sub(o.GndAt) < 6*time.Minute && now.Sub(t.GndAt) < 6*time.Minute {
			r, h = 5*geo.Nm, 6000
		}
		if t.Pos.Sub(o.Pos).Len() < r && traffic.SpokenType(t.Type) == traffic.SpokenType(o.Type) && math.Abs(t.AltFt-o.AltFt) < h {
			l = append(l, t)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Pos.Sub(o.Pos).Len() < l[j].Pos.Sub(o.Pos).Len() })
	m := map[string]bool{}
	for _, t := range l[:min(len(l), p.Flight-1)] {
		m[t.ID] = true
	}
	return m
}

// flightTail completes a clearance given to the whole flight.
func (e *Engine) flightTail(p *Pilot, what string) string {
	if p.Flight < 2 || p.Split {
		return ""
	}
	switch what {
	case "takeoff":
		return fmt.Sprintf(", flight of %s, 20 seconds in trail", phrase.Small(p.Flight))
	case "break":
		return ", 5 seconds break interval"
	}
	return fmt.Sprintf(", flight of %s", phrase.Small(p.Flight))
}

// split separates the flight for individual approaches.
func (e *Engine) split(p *Pilot, o *traffic.Track) {
	switch {
	case p.Flight < 2:
		e.say(p, "", "", "I have you as a single ship, say number in flight")
	case o != nil && o.Ground:
		e.say(p, "", "", "roger, taxi individually, wingmen follow the leader")
	default:
		n := p.Flight
		p.Split = true
		e.say(p, "", "", "flight split approved, lead number 1, wingm%sn 2 miles in trail, 500 feet above until established, %d individual landings, lead continue", map[bool]string{true: "a", false: "e"}[n == 2], n)
	}
}

// ---- Refuelling ----------------------------------------------------------------

// tanker finds the nearest friendly tanker.
func (e *Engine) tanker(id string) *traffic.Track {
	o := e.Tr.Own
	if o == nil {
		return nil
	}
	for _, t := range e.Tr.List() { // only the first one counts without an identifier
		if id != "" && t.ID != id {
			continue
		}
		if s := e.sideOf(t); !t.Ground && t.GS > 60 && ReTanker.MatchString(t.Type) && s != "hostile" && s != "neutral" {
			if id != "" {
				return t
			}
			best := t
			for _, x := range e.Tr.List() {
				if y := e.sideOf(x); !x.Ground && x.GS > 60 && ReTanker.MatchString(x.Type) && y != "hostile" && y != "neutral" && x.Pos.Sub(o.Pos).Len() < best.Pos.Sub(o.Pos).Len() {
					best = x
				}
			}
			return best
		}
	}
	return nil
}

// cutoff is the heading that intercepts a moving aircraft at your current speed.
func cutoff(o, t *traffic.Track) float64 {
	v := t.Pos.Sub(o.Pos)
	spd := math.Max(o.GS, 250) * geo.Kt
	at := v
	for i := 0; i < 6; i++ {
		at = v.Add(geo.DirVec(t.Trk).Mul(t.GS * geo.Kt * at.Len() / spd))
	}
	if at.Len() > 3*v.Len() {
		return v.Hdg() // tail chase: leading makes no sense
	}
	return at.Hdg()
}

func (e *Engine) tankerText(o, t *traffic.Track) string {
	v := t.Pos.Sub(o.Pos)
	return fmt.Sprintf("tanker bears %s, %s, %s, tracking %s, %d knots", e.Mag(v.Hdg()), phrase.Miles(v.Len()), thousands(t.AltFt), phrase.Cardinal(t.Trk), phrase.Round(t.GS, 10))
}

// join starts the rendezvous with the tanker.
func (e *Engine) join(p *Pilot) {
	o, t := e.Tr.Own, e.tanker("")
	if t == nil {
		e.say(p, "", "", "no tanker on station")
		return
	}
	p.Tank, p.tankAt, p.tankNear = t.ID, e.Now(), false
	h := cutoff(o, t)
	p.VecHdg = h
	e.say(p, "", "", "%s, steer %s, approach 1000 feet below", e.tankerText(o, t), e.Mag(h))
}

// joinWatch corrects the heading and warns before arrival. The DCS tanker keeps
// its own radio: only it clears you for contact.
func (e *Engine) joinWatch(p *Pilot, quiet bool) bool {
	if p.Tank == "" {
		return false
	}
	o, t := e.Tr.Own, e.tanker(p.Tank)
	if t == nil {
		if quiet && e.Now().Sub(p.tankAt) > 20*time.Second {
			p.Tank = ""
			e.say(p, "", "", "tanker contact lost, say intentions")
		}
		return false
	}
	d := t.Pos.Sub(o.Pos).Len()
	since := e.Now().Sub(p.tankAt)
	switch {
	case !quiet:
	case d < 1*geo.Nm && math.Abs(t.AltFt-o.AltFt) < 2500:
		p.Tank = ""
		e.say(p, "", "", "you are with the tanker, call the tanker on its own frequency, report refuel complete")
		return true
	case d < 6*geo.Nm && !p.tankNear:
		p.tankNear, p.tankAt = true, e.Now()
		alt := "same altitude"
		if x := t.AltFt - o.AltFt; math.Abs(x) >= 300 {
			alt = fmt.Sprintf("%d feet %s", phrase.Round(math.Abs(x), 100), map[bool]string{true: "above", false: "below"}[x > 0])
		}
		slow := ""
		if o.GS > t.GS+120 {
			slow = fmt.Sprintf(", reduce speed, closure %d knots", phrase.Round(o.GS-t.GS, 10))
		}
		e.say(p, "", "", "tanker %s, %s, %s%s, join on the left side, report visual", phrase.Clock(t.Pos.Sub(o.Pos).Hdg(), o.Trk), phrase.Miles(d), alt, slow)
		return true
	case d >= 6*geo.Nm && since > 45*time.Second:
		h := cutoff(o, t)
		if math.Abs(geo.AngDiff(h, p.VecHdg)) > 12 || since > 150*time.Second {
			p.tankAt, p.VecHdg = e.Now(), h
			e.say(p, "", "", "steer %s, tanker %s, %s", e.Mag(h), phrase.Miles(d), thousands(t.AltFt))
			return true
		}
	}
	return false
}

// ---- Runway wrongly occupied -------------------------------------------------

// beside: an aircraft of the same type, stopped on the runway next to or behind
// the pilot, is a companion waiting to take off with them, even if the pilot did
// not announce a formation. Ahead of them, it blocks the take-off.
func (e *Engine) beside(p *Pilot, t *traffic.Track, rwy string) bool {
	o := e.track(p)
	if o == nil || p.Split || !o.Ground || !o.OnRunway(e.F) || t.GS > 5 || o.Type == "" || traffic.SpokenType(t.Type) != traffic.SpokenType(o.Type) || e.peerIn(t, PhLineup, PhTakeoff, PhRollout) {
		return false
	}
	mine, _ := e.F.Rel(rwy, o.Pos)
	his, _ := e.F.Rel(rwy, t.Pos)
	if mine-his > 100 || t.Pos.Sub(o.Pos).Len() > 1000 {
		return false
	}
	p.mates[t.ID] = e.Now().Add(-time.Minute) // and it stays a companion once airborne
	return true
}

var (
	reRwyClear  = phrase.RegexpMust(`\brunway (?:\w+ ){0,3}?(?:is |looks |appears |seems )?(?:all |now |completely |totally )*(?:clear(?:ed)?|empty|free)\b|\b(?:no ?(?:body|one|1)|nothing|no (?:other )?(?:traffic|aircraft|planes?|sukhois?)) (?:is )?(?:on|at) (?:the |this |that |your )?(?:active )?runway\b|\b(?:empty|free|clear) runway\b`)
	reNotClear  = phrase.RegexpMust(`\b(?:if|when|until|once) (?:the |that )?(?:active )?runway\b|\bnot (?:clear(?:ed)?|free|empty)\b|\bclear(?:ed)? (?:of|to|for)\b|\bvacat|\brunway \w+ clear(?:ed)? (?:of|to|for)\b`)
	reAskClear  = phrase.RegexpMust(`\b(?:is|confirm|verify|check) (?:that )?(?:the )?(?:active )?runway\b|\bis there\b`)
	reWillClear = phrase.RegexpMust(`\breport\b`)
	reTrafOnly  = phrase.RegexpMust(`\bclear(?:ed)? of (?:all |any )?traffic\b`)
)

// runwayClear: the pilot says the runway is clear while ATC is holding them for an
// aircraft stopped on it. They can see it, ATC believes them; an aircraft that
// moves, or that ATC controls, always counts.
func (e *Engine) runwayClear(p *Pilot, q nlu.Parsed) bool {
	o := e.track(p)
	norm := reTrafOnly.ReplaceAllString(q.Norm, "clear")
	if o == nil || !o.Ground || p.Phase == PhRollout || p.Landed || !reRwyClear.MatchString(norm) || reNotClear.MatchString(norm) {
		return false
	}
	p.Contacted = true
	if p.Pending != "takeoff" {
		if reAskClear.MatchString(norm) {
			return false
		}
		e.say(p, "", "", "roger")
		return true
	}
	if reWillClear.MatchString(norm) {
		return true // readback of "report runway clear"
	}
	if !reAskClear.MatchString(norm) {
		for _, t := range e.Others(p) {
			if t.OnRunway(e.F) && t.GS < 5 {
				if p.gone == nil {
					p.gone = map[string]geo.Vec{}
				}
				p.gone[t.ID] = t.Pos
			}
		}
	}
	q.Intent, q.Score, q.Request = "takeoff", 1, true
	e.wantTakeoff(p, q)
	return true
}
