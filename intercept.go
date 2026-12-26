package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Contrôle d'interception par l'AWACS : engagement, caps de coupe, manœuvres de
// la cible, fusion, puis groupe suivant.

type icpt struct {
	id     string
	bogey  bool // identité inconnue : identification à vue, sans tir
	hdg    float64
	asp    string // présentation annoncée, sans la direction
	last   Vec    // dernière position connue
	alt    float64
	at     time.Time // dernier message
	lost   time.Time // cible perdue depuis
	merged time.Time
	own    bool // le pilote a la cible sur son radar : plus de caps
}

const icptMax = 100 * nm

func (e *Engine) groupOf(id string) *group {
	for _, g := range e.groups(150 * nm) {
		if g.lead.ID == id {
			return &g
		}
		if t := e.Tr.Others[id]; t != nil && g.lead.Pos.Sub(t.Pos).Len() < 3*nm && g.side == e.sideOf(t) {
			g.lead = t
			g.dist = t.Pos.Sub(e.Tr.Own.Pos).Len()
			return &g
		}
	}
	return nil
}

// pointAt donne le cap d'interception : devant une cible hostile, puis derrière
// un inconnu qu'il faut identifier.
func (e *Engine) pointAt(g *group) float64 {
	o, t := e.Tr.Own, g.lead
	if g.side == "bogey" && g.dist < 15*nm {
		x := *t
		x.Pos = t.Pos.Add(dirVec(t.Trk).Mul(-1.5 * nm))
		return cutoff(o, &x)
	}
	return cutoff(o, t)
}

func (e *Engine) commit(p *Pilot, skip string) {
	o := e.Tr.Own
	var best *group
	for _, g := range e.groups(icptMax) {
		if g.lead.ID == skip || g.side != "hostile" && g.side != "bogey" {
			continue
		}
		if best == nil || best.side == "bogey" && g.side == "hostile" {
			best = &g
		}
		if best.side == "hostile" {
			break
		}
	}
	if best == nil {
		e.icpt = nil
		e.say(p, "", "", "negative, picture clean, resume")
		return
	}
	if o.Ground {
		e.scramble(p, *best)
		return
	}
	h := e.pointAt(best)
	i := &icpt{id: best.lead.ID, bogey: best.side == "bogey", hdg: h, asp: strings.Fields(aspect(best.lead, o.Pos))[0], last: best.lead.Pos, alt: best.lead.AltFt, at: e.Now()}
	e.icpt = i
	p.told["group"+i.id] = e.Now()
	what := "commit, target group " + e.braa(*best)
	if i.bogey {
		what += ", identify, do not fire"
	}
	e.say(p, "", "", "%s, %s%s", what, e.vectorTo(o, h), e.climbTo(o, best.lead.AltFt))
}

func (e *Engine) vectorTo(o *Track, h float64) string { return "vector " + e.mag(h) }

func (e *Engine) climbTo(o *Track, alt float64) string {
	want := math.Max(alt, float64(e.mva(o, o.Trk, 5000)))
	switch {
	case want > o.AltFt+4000:
		return ", climb " + thousands(want)
	case want < o.AltFt-8000:
		return ", target low"
	}
	return ""
}

// icptAsk traite les mots du pilote pendant une interception.
func (e *Engine) icptAsk(p *Pilot, in, norm string) bool {
	i := e.icpt
	switch in {
	case "commit":
		if !e.Tr.SeesOthers {
			e.say(p, "", "", "no picture available, unable to control an intercept")
			return true
		}
		e.commit(p, "")
	case "skip":
		e.icpt = nil
		e.say(p, "", "", "roger, skip it, resume")
	case "nexttgt":
		skip := ""
		if i != nil {
			skip = i.id
		}
		e.commit(p, skip)
	case "judy":
		if i == nil {
			return false
		}
		i.own = true
		e.say(p, "", "", "roger, your intercept")
	case "help":
		if i == nil {
			return false
		}
		i.own, i.at = false, time.Time{}
	default:
		return false
	}
	return true
}

// icptWatch suit l'interception ; vrai si un message vient d'être dit.
func (e *Engine) icptWatch(p *Pilot, quiet bool) bool {
	i, o, now := e.icpt, e.Tr.Own, e.Now()
	if i == nil || o == nil {
		return false
	}
	if o.Ground {
		e.icpt = nil
		return false
	}
	g := e.groupOf(i.id)
	if g == nil {
		if i.lost.IsZero() {
			i.lost = now
		}
		if !quiet || now.Sub(i.lost) < 14*time.Second {
			return false
		}
		e.icpt = nil
		d := i.last.Sub(o.Pos)
		if d.Len() < 40*nm {
			for _, x := range e.foes(icptMax) {
				e.say(p, "", "", "target group vanished, next group %s, say commit or skip it", e.braa(x))
				p.told["group"+x.lead.ID] = now
				return true
			}
			e.say(p, "", "", "target group vanished, picture clean, resume")
			return true
		}
		e.say(p, "", "", "target group faded, last position %s, %s, %s, resume", e.mag(d.Hdg()), miles(d.Len()), thousands(i.alt))
		return true
	}
	i.lost, i.last, i.alt = time.Time{}, g.lead.Pos, g.lead.AltFt
	p.told["group"+i.id] = now // pas d'alerte en double
	since := now.Sub(i.at)
	asp := strings.Fields(aspect(g.lead, o.Pos))[0]
	switch {
	case g.dist < 3*nm:
		if i.merged.IsZero() {
			i.merged, i.at = now, now
			e.say(p, "", "", "merged")
			return true
		}
		return false
	case !i.merged.IsZero():
		if quiet && g.dist > 5*nm && since > 15*time.Second {
			i.merged, i.at, i.own, i.asp = time.Time{}, now, false, asp
			e.say(p, "", "", "target group %s", e.braa(*g))
			return true
		}
		return false
	case !quiet:
		return false
	case asp != i.asp && since > 6*time.Second:
		i.asp, i.at = asp, now
		h := e.pointAt(g)
		s := ""
		if !i.own && math.Abs(angDiff(h, i.hdg)) > 8 {
			i.hdg = h
			s = ", " + e.vectorTo(o, h)
		}
		e.say(p, "", "", "target group maneuver, %s, %s%s", aspect(g.lead, o.Pos), miles(g.dist), s)
		return true
	case i.own:
		return false
	}
	every := 45 * time.Second
	if g.dist < 40*nm {
		every = 25 * time.Second
	}
	if g.dist < 15*nm {
		every = 14 * time.Second
	}
	h := e.pointAt(g)
	switch {
	case math.Abs(angDiff(h, o.Trk)) > 12 && since > every/2:
		i.hdg, i.at = h, now
		e.say(p, "", "", "%s, target group %s, %s", e.vectorTo(o, h), miles(g.dist), thousands(g.lead.AltFt))
		return true
	case since > every:
		i.hdg, i.at = h, now
		if i.bogey && g.dist < 8*nm {
			e.say(p, "", "", "target group %s, %s, %s, report identified", clock(g.lead.Pos.Sub(o.Pos).Hdg(), o.Trk), miles(g.dist), thousands(g.lead.AltFt))
			return true
		}
		e.say(p, "", "", "target group %s", e.braa(*g))
		return true
	}
	return false
}

// splashed : après une victoire annoncée, la suite.
func (e *Engine) splashed(p *Pilot) {
	s := "copy splash"
	if e.icpt != nil {
		if e.groupOf(e.icpt.id) == nil || e.icpt.last.Sub(e.Tr.Own.Pos).Len() > 25*nm {
			e.icpt = nil
		} else if g := e.groupOf(e.icpt.id); g.n > 1 {
			s += fmt.Sprintf(", %d contacts remaining, %s", g.n-1, "group "+e.braa(*g))
		}
	}
	e.say(p, "", "", "%s", s)
}
