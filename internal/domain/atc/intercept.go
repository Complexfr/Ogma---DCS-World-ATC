package atc

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Intercept control by the AWACS: commit, cut-off headings, target manoeuvres,
// merge, then next group.

type icpt struct {
	id     string
	bogey  bool // unknown identity: visual identification, no firing
	Hdg    float64
	asp    string  // aspect called, without the direction
	last   geo.Vec // last known position
	alt    float64
	at     time.Time // last message
	lost   time.Time // target lost since
	merged time.Time
	own    bool // the pilot has the target on their radar: no more headings
}

const icptMax = 100 * geo.Nm

func (e *Engine) groupOf(id string) *group {
	for _, g := range e.groups(150 * geo.Nm) {
		if g.lead.ID == id {
			return &g
		}
		if t := e.Tr.Others[id]; t != nil && g.lead.Pos.Sub(t.Pos).Len() < 3*geo.Nm && g.side == e.sideOf(t) {
			g.lead = t
			g.dist = t.Pos.Sub(e.Tr.Own.Pos).Len()
			return &g
		}
	}
	return nil
}

// pointAt gives the intercept heading: ahead of a hostile target, or behind an
// unknown that must be identified.
func (e *Engine) pointAt(g *group) float64 {
	o, t := e.Tr.Own, g.lead
	if g.side == "bogey" && g.dist < 15*geo.Nm {
		x := *t
		x.Pos = t.Pos.Add(geo.DirVec(t.Trk).Mul(-1.5 * geo.Nm))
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
		e.Icpt = nil
		e.say(p, "", "", "negative, picture clean, resume")
		return
	}
	if o.Ground {
		e.scramble(p, *best)
		return
	}
	h := e.pointAt(best)
	i := &icpt{id: best.lead.ID, bogey: best.side == "bogey", Hdg: h, asp: strings.Fields(aspect(best.lead, o.Pos))[0], last: best.lead.Pos, alt: best.lead.AltFt, at: e.Now()}
	e.Icpt = i
	p.Told["group"+i.id] = e.Now()
	what := "commit, target group " + e.braa(*best)
	if i.bogey {
		what += ", identify, do not fire"
	}
	e.say(p, "", "", "%s, %s%s", what, e.vectorTo(o, h), e.climbTo(o, best.lead.AltFt))
}

func (e *Engine) vectorTo(o *traffic.Track, h float64) string { return "vector " + e.Mag(h) }

func (e *Engine) climbTo(o *traffic.Track, alt float64) string {
	want := math.Max(alt, float64(e.mva(o, o.Trk, 5000)))
	switch {
	case want > o.AltFt+4000:
		return ", climb " + thousands(want)
	case want < o.AltFt-8000:
		return ", target low"
	}
	return ""
}

// icptAsk handles the pilot's words during an intercept.
func (e *Engine) icptAsk(p *Pilot, in, norm string) bool {
	i := e.Icpt
	switch in {
	case "commit":
		if !e.Tr.SeesOthers {
			e.say(p, "", "", "no picture available, unable to control an intercept")
			return true
		}
		e.commit(p, "")
	case "skip":
		e.Icpt = nil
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

// icptWatch follows the intercept; true if a message has just been said.
func (e *Engine) icptWatch(p *Pilot, quiet bool) bool {
	i, o, now := e.Icpt, e.Tr.Own, e.Now()
	if i == nil || o == nil {
		return false
	}
	if o.Ground {
		e.Icpt = nil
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
		e.Icpt = nil
		d := i.last.Sub(o.Pos)
		if d.Len() < 40*geo.Nm {
			for _, x := range e.foes(icptMax) {
				e.say(p, "", "", "target group vanished, next group %s, say commit or skip it", e.braa(x))
				p.Told["group"+x.lead.ID] = now
				return true
			}
			e.say(p, "", "", "target group vanished, picture clean, resume")
			return true
		}
		e.say(p, "", "", "target group faded, last position %s, %s, %s, resume", e.Mag(d.Hdg()), phrase.Miles(d.Len()), thousands(i.alt))
		return true
	}
	i.lost, i.last, i.alt = time.Time{}, g.lead.Pos, g.lead.AltFt
	p.Told["group"+i.id] = now // no duplicate alert
	since := now.Sub(i.at)
	asp := strings.Fields(aspect(g.lead, o.Pos))[0]
	switch {
	case g.dist < 3*geo.Nm:
		if i.merged.IsZero() {
			i.merged, i.at = now, now
			e.say(p, "", "", "merged")
			return true
		}
		return false
	case !i.merged.IsZero():
		if quiet && g.dist > 5*geo.Nm && since > 15*time.Second {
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
		if !i.own && math.Abs(geo.AngDiff(h, i.Hdg)) > 8 {
			i.Hdg = h
			s = ", " + e.vectorTo(o, h)
		}
		e.say(p, "", "", "target group maneuver, %s, %s%s", aspect(g.lead, o.Pos), phrase.Miles(g.dist), s)
		return true
	case i.own:
		return false
	}
	every := 45 * time.Second
	if g.dist < 40*geo.Nm {
		every = 25 * time.Second
	}
	if g.dist < 15*geo.Nm {
		every = 14 * time.Second
	}
	h := e.pointAt(g)
	switch {
	case math.Abs(geo.AngDiff(h, o.Trk)) > 12 && since > every/2:
		i.Hdg, i.at = h, now
		e.say(p, "", "", "%s, target group %s, %s", e.vectorTo(o, h), phrase.Miles(g.dist), thousands(g.lead.AltFt))
		return true
	case since > every:
		i.Hdg, i.at = h, now
		if i.bogey && g.dist < 8*geo.Nm {
			e.say(p, "", "", "target group %s, %s, %s, report identified", phrase.Clock(g.lead.Pos.Sub(o.Pos).Hdg(), o.Trk), phrase.Miles(g.dist), thousands(g.lead.AltFt))
			return true
		}
		e.say(p, "", "", "target group %s", e.braa(*g))
		return true
	}
	return false
}

// splashed: what comes next after a kill is called.
func (e *Engine) splashed(p *Pilot) {
	s := "copy splash"
	if e.Icpt != nil {
		if e.groupOf(e.Icpt.id) == nil || e.Icpt.last.Sub(e.Tr.Own.Pos).Len() > 25*geo.Nm {
			e.Icpt = nil
		} else if g := e.groupOf(e.Icpt.id); g.n > 1 {
			s += fmt.Sprintf(", %d contacts remaining, %s", g.n-1, "group "+e.braa(*g))
		}
	}
	e.say(p, "", "", "%s", s)
}
