package main

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// ---- Patrouille --------------------------------------------------------------

// wingmen reconnaît les ailiers annoncés : même type, les plus proches du
// leader, à moins de 1,5 mille en vol ou de 400 m au sol. Après un décollage
// l'un derrière l'autre, ils ont quelques minutes pour se rassembler.
func (e *Engine) wingmen(p *Pilot) map[string]bool {
	o := e.track(p)
	if p.Flight < 2 || p.Split || o == nil {
		return nil
	}
	lim := 1.5 * nm
	if o.Ground {
		lim = 400
	}
	var l []*Track
	for _, t := range e.Tr.List() {
		r, h := lim, 2500.0
		if now := e.Now(); !o.Ground && now.Sub(o.gndAt) < 6*time.Minute && now.Sub(t.gndAt) < 6*time.Minute {
			r, h = 5*nm, 6000
		}
		if t.Pos.Sub(o.Pos).Len() < r && spokenType(t.Type) == spokenType(o.Type) && math.Abs(t.AltFt-o.AltFt) < h {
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

// flightTail complète une autorisation donnée à toute la patrouille.
func (e *Engine) flightTail(p *Pilot, what string) string {
	if p.Flight < 2 || p.Split {
		return ""
	}
	switch what {
	case "takeoff":
		return fmt.Sprintf(", flight of %s, 20 seconds in trail", small(p.Flight))
	case "break":
		return ", 5 seconds break interval"
	}
	return fmt.Sprintf(", flight of %s", small(p.Flight))
}

// split sépare la patrouille pour des approches individuelles.
func (e *Engine) split(p *Pilot, o *Track) {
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

// ---- Ravitaillement ------------------------------------------------------------

// tanker cherche le ravitailleur ami le plus proche.
func (e *Engine) tanker(id string) *Track {
	o := e.Tr.Own
	if o == nil {
		return nil
	}
	for _, t := range e.Tr.List() { // seul le premier compte sans identifiant
		if id != "" && t.ID != id {
			continue
		}
		if s := e.sideOf(t); !t.Ground && t.GS > 60 && reTanker.MatchString(t.Type) && s != "hostile" && s != "neutral" {
			if id != "" {
				return t
			}
			best := t
			for _, x := range e.Tr.List() {
				if y := e.sideOf(x); !x.Ground && x.GS > 60 && reTanker.MatchString(x.Type) && y != "hostile" && y != "neutral" && x.Pos.Sub(o.Pos).Len() < best.Pos.Sub(o.Pos).Len() {
					best = x
				}
			}
			return best
		}
	}
	return nil
}

// cutoff est le cap qui rejoint un avion en mouvement à ta vitesse actuelle.
func cutoff(o, t *Track) float64 {
	v := t.Pos.Sub(o.Pos)
	spd := math.Max(o.GS, 250) * kt
	at := v
	for i := 0; i < 6; i++ {
		at = v.Add(dirVec(t.Trk).Mul(t.GS * kt * at.Len() / spd))
	}
	if at.Len() > 3*v.Len() {
		return v.Hdg() // poursuite : l'avance n'a pas de sens
	}
	return at.Hdg()
}

func (e *Engine) tankerText(o, t *Track) string {
	v := t.Pos.Sub(o.Pos)
	return fmt.Sprintf("tanker bears %s, %s, %s, tracking %s, %d knots", e.mag(v.Hdg()), miles(v.Len()), thousands(t.AltFt), cardinal(t.Trk), round(t.GS, 10))
}

// join commence le rendez-vous avec le ravitailleur.
func (e *Engine) join(p *Pilot) {
	o, t := e.Tr.Own, e.tanker("")
	if t == nil {
		e.say(p, "", "", "no tanker on station")
		return
	}
	p.tank, p.tankAt, p.tankNear = t.ID, e.Now(), false
	h := cutoff(o, t)
	p.vecHdg = h
	e.say(p, "", "", "%s, steer %s, approach 1000 feet below", e.tankerText(o, t), e.mag(h))
}

// joinWatch corrige le cap et prévient avant l'arrivée. Le ravitailleur de DCS
// garde sa propre radio : lui seul donne l'autorisation de contact.
func (e *Engine) joinWatch(p *Pilot, quiet bool) bool {
	if p.tank == "" {
		return false
	}
	o, t := e.Tr.Own, e.tanker(p.tank)
	if t == nil {
		if quiet && e.Now().Sub(p.tankAt) > 20*time.Second {
			p.tank = ""
			e.say(p, "", "", "tanker contact lost, say intentions")
		}
		return false
	}
	d := t.Pos.Sub(o.Pos).Len()
	since := e.Now().Sub(p.tankAt)
	switch {
	case !quiet:
	case d < 1*nm && math.Abs(t.AltFt-o.AltFt) < 2500:
		p.tank = ""
		e.say(p, "", "", "you are with the tanker, call the tanker on its own frequency, report refuel complete")
		return true
	case d < 6*nm && !p.tankNear:
		p.tankNear, p.tankAt = true, e.Now()
		alt := "same altitude"
		if x := t.AltFt - o.AltFt; math.Abs(x) >= 300 {
			alt = fmt.Sprintf("%d feet %s", round(math.Abs(x), 100), map[bool]string{true: "above", false: "below"}[x > 0])
		}
		slow := ""
		if o.GS > t.GS+120 {
			slow = fmt.Sprintf(", reduce speed, closure %d knots", round(o.GS-t.GS, 10))
		}
		e.say(p, "", "", "tanker %s, %s, %s%s, join on the left side, report visual", clock(t.Pos.Sub(o.Pos).Hdg(), o.Trk), miles(d), alt, slow)
		return true
	case d >= 6*nm && since > 45*time.Second:
		h := cutoff(o, t)
		if math.Abs(angDiff(h, p.vecHdg)) > 12 || since > 150*time.Second {
			p.tankAt, p.vecHdg = e.Now(), h
			e.say(p, "", "", "steer %s, tanker %s, %s", e.mag(h), miles(d), thousands(t.AltFt))
			return true
		}
	}
	return false
}

// ---- Piste occupée à tort ----------------------------------------------------

// beside : un avion du même type, arrêté sur la piste à côté ou derrière le
// pilote, est un compagnon qui attend de décoller avec lui, même si le pilote
// n'a pas annoncé de patrouille. Devant lui, il gêne le décollage.
func (e *Engine) beside(p *Pilot, t *Track, rwy string) bool {
	o := e.track(p)
	if o == nil || p.Split || !o.Ground || !o.onRunway(e.F) || t.GS > 5 || o.Type == "" || spokenType(t.Type) != spokenType(o.Type) || e.peerIn(t, phLineup, phTakeoff, phRollout) {
		return false
	}
	mine, _ := e.F.Rel(rwy, o.Pos)
	his, _ := e.F.Rel(rwy, t.Pos)
	if mine-his > 100 || t.Pos.Sub(o.Pos).Len() > 1000 {
		return false
	}
	p.mates[t.ID] = e.Now().Add(-time.Minute) // et il reste un compagnon une fois en l'air
	return true
}

var (
	reRwyClear  = regexpMust(`\brunway (?:\w+ ){0,3}?(?:is |looks |appears |seems )?(?:all |now |completely |totally )*(?:clear(?:ed)?|empty|free)\b|\b(?:no ?(?:body|one|1)|nothing|no (?:other )?(?:traffic|aircraft|planes?|sukhois?)) (?:is )?(?:on|at) (?:the |this |that |your )?(?:active )?runway\b|\b(?:empty|free|clear) runway\b`)
	reNotClear  = regexpMust(`\b(?:if|when|until|once) (?:the |that )?(?:active )?runway\b|\bnot (?:clear(?:ed)?|free|empty)\b|\bclear(?:ed)? (?:of|to|for)\b|\bvacat|\brunway \w+ clear(?:ed)? (?:of|to|for)\b`)
	reAskClear  = regexpMust(`\b(?:is|confirm|verify|check) (?:that )?(?:the )?(?:active )?runway\b|\bis there\b`)
	reWillClear = regexpMust(`\breport\b`)
	reTrafOnly  = regexpMust(`\bclear(?:ed)? of (?:all |any )?traffic\b`)
)

// runwayClear : le pilote dit que la piste est libre alors que l'ATC le fait
// attendre pour un avion arrêté dessus. Il la voit, l'ATC le croit ; un avion qui
// bouge, ou qu'il contrôle, compte toujours.
func (e *Engine) runwayClear(p *Pilot, q Parsed) bool {
	o := e.track(p)
	norm := reTrafOnly.ReplaceAllString(q.Norm, "clear")
	if o == nil || !o.Ground || p.Phase == phRollout || p.landed || !reRwyClear.MatchString(norm) || reNotClear.MatchString(norm) {
		return false
	}
	p.contacted = true
	if p.Pending != "takeoff" {
		if reAskClear.MatchString(norm) {
			return false
		}
		e.say(p, "", "", "roger")
		return true
	}
	if reWillClear.MatchString(norm) {
		return true // collationnement de « report runway clear »
	}
	if !reAskClear.MatchString(norm) {
		for _, t := range e.others(p) {
			if t.onRunway(e.F) && t.GS < 5 {
				if p.gone == nil {
					p.gone = map[string]Vec{}
				}
				p.gone[t.ID] = t.Pos
			}
		}
	}
	q.Intent, q.Score, q.Request = "takeoff", 1, true
	e.wantTakeoff(p, q)
	return true
}
