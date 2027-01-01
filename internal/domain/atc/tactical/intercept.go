package tactical

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tower"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Intercept guides a fighter to its target.
type Intercept struct {
	*desk.Desk
	Ranges *Ranges

	Icpt *icpt
}

// Intercept control by the AWACS: commit, cut-off headings, target manoeuvres,
// merge, then next group.

type icpt struct {
	id     string
	bogey  bool // unknown identity: visual identification, no firing
	Hdg    float64
	asp    string  // aspect called, without the direction
	lat    float64 // last known position, which stays right if the airfield followed changes
	lon    float64
	alt    float64
	at     time.Time // last message
	lost   time.Time // target lost since
	merged time.Time
	own    bool // the pilot has the target on their radar: no more headings
}

func (e *Intercept) groupOf(id string) *model.Group {
	for _, g := range e.Groups(config.Awacs.Radar) {
		if g.Lead.ID == id {
			return &g
		}
		if t := e.Tr.Others[id]; t != nil && g.Lead.Pos.Sub(t.Pos).Len() < config.Awacs.GroupWidth && g.Side == e.SideOf(t) {
			g.Lead = t
			g.Dist = t.Pos.Sub(e.Tr.Own.Pos).Len()
			return &g
		}
	}
	return nil
}

// pointAt gives the intercept heading: ahead of a hostile target, or behind an
// unknown that must be identified.
func (e *Intercept) pointAt(g *model.Group) float64 {
	o, t := e.Tr.Own, g.Lead
	if g.Side == "bogey" && g.Dist < config.Intercept.BogeyStern {
		x := *t
		x.Pos = t.Pos.Add(geo.DirVec(t.Trk).Mul(config.Intercept.SternAim))
		return tower.Cutoff(o, &x)
	}
	return tower.Cutoff(o, t)
}

func (e *Intercept) commit(p *model.Pilot, skip string) {
	o := e.Tr.Own
	var best *model.Group
	for _, g := range e.Groups(config.Intercept.Max) {
		if g.Lead.ID == skip || g.Side != "hostile" && g.Side != "bogey" {
			continue
		}
		if best == nil || best.Side == "bogey" && g.Side == "hostile" {
			best = &g
		}
		if best.Side == "hostile" {
			break
		}
	}
	if best == nil {
		e.Icpt = nil
		e.Say(p, "", "", "negative, picture clean, resume")
		return
	}
	if o.Ground {
		e.Ranges.scramble(p, *best)
		return
	}
	h := e.pointAt(best)
	i := &icpt{id: best.Lead.ID, bogey: best.Side == "bogey", Hdg: h, asp: aspectWord(best.Lead, o.Pos), alt: best.Lead.AltFt, at: e.Now()}
	i.lat, i.lon = e.F.Geo(best.Lead.Pos)
	e.Icpt = i
	p.Told["group"+i.id] = e.Now()
	what := "commit, target group " + e.Braa(*best)
	if i.bogey {
		what += ", identify, do not fire"
	}
	e.Say(p, "", "", "%s, %s%s", what, e.vectorTo(o, h), e.climbTo(o, best.Lead.AltFt))
}

func (e *Intercept) vectorTo(o *traffic.Track, h float64) string { return "vector " + e.Mag(h) }

func (e *Intercept) climbTo(o *traffic.Track, alt float64) string {
	want := math.Max(alt, float64(e.Mva(o, o.Trk, 5000)))
	switch {
	case want > o.AltFt+4000:
		return ", climb " + model.Thousands(want)
	case want < o.AltFt-8000:
		return ", target low"
	}
	return ""
}

// icptAsk handles the pilot's words during an intercept.
func (e *Intercept) icptAsk(p *model.Pilot, in, norm string) bool {
	i := e.Icpt
	switch in {
	case "commit":
		if !e.Tr.SeesOthers {
			e.Say(p, "", "", "no picture available, unable to control an intercept")
			return true
		}
		e.commit(p, "")
	case "skip":
		e.Icpt = nil
		e.Say(p, "", "", "roger, skip it, resume")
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
		e.Say(p, "", "", "roger, your intercept")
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
func (e *Intercept) icptWatch(p *model.Pilot, quiet bool) bool {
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
		return e.targetLost(p, quiet)
	}
	i.lost, i.alt = time.Time{}, g.Lead.AltFt
	i.lat, i.lon = e.F.Geo(g.Lead.Pos)
	p.Told["group"+i.id] = now // no duplicate alert
	asp := aspectWord(g.Lead, o.Pos)
	switch {
	case g.Dist < config.Intercept.Merged:
		if !i.merged.IsZero() {
			return false
		}
		i.merged, i.at = now, now
		e.Say(p, "", "", "merged")
		return true
	case !i.merged.IsZero():
		if quiet && g.Dist > config.Intercept.Separated && now.Sub(i.at) > config.Intercept.SeparatedAfter {
			i.merged, i.at, i.own, i.asp = time.Time{}, now, false, asp
			e.Say(p, "", "", "target group %s", e.Braa(*g))
			return true
		}
		return false
	case !quiet:
		return false
	}
	return e.targetTurned(p, g, asp) || !i.own && e.steer(p, g)
}

// aspectWord is the aspect of an aircraft, without the direction.
func aspectWord(t *traffic.Track, own geo.Vec) string {
	return strings.Fields(desk.Aspect(t, own))[0]
}

// targetLost ends the intercept when the radar has not seen the target for a while.
func (e *Intercept) targetLost(p *model.Pilot, quiet bool) bool {
	i, now := e.Icpt, e.Now()
	if i.lost.IsZero() {
		i.lost = now
	}
	if !quiet || now.Sub(i.lost) < config.Intercept.LostAfter {
		return false
	}
	e.Icpt = nil
	d := e.F.Local(i.lat, i.lon).Sub(e.Tr.Own.Pos)
	if d.Len() >= config.Intercept.FadedFar {
		e.Say(p, "", "", "target group faded, last position %s, %s, %s, resume", e.Mag(d.Hdg()), phrase.Miles(d.Len()), model.Thousands(i.alt))
		return true
	}
	if l := e.Foes(config.Intercept.Max); len(l) > 0 {
		e.Say(p, "", "", "target group vanished, next group %s, say commit or skip it", e.Braa(l[0]))
		p.Told["group"+l[0].Lead.ID] = now
		return true
	}
	e.Say(p, "", "", "target group vanished, picture clean, resume")
	return true
}

// targetTurned reports a target that now flies another way, with a new heading if needed.
func (e *Intercept) targetTurned(p *model.Pilot, g *model.Group, asp string) bool {
	i, o, now := e.Icpt, e.Tr.Own, e.Now()
	if asp == i.asp || now.Sub(i.at) <= config.Intercept.TurnedEvery {
		return false
	}
	i.asp, i.at = asp, now
	h := e.pointAt(g)
	s := ""
	if !i.own && math.Abs(geo.AngDiff(h, i.Hdg)) > 8 {
		i.Hdg = h
		s = ", " + e.vectorTo(o, h)
	}
	e.Say(p, "", "", "target group maneuver, %s, %s%s", desk.Aspect(g.Lead, o.Pos), phrase.Miles(g.Dist), s)
	return true
}

// steer gives the heading or the position of the target, more often as it gets closer.
func (e *Intercept) steer(p *model.Pilot, g *model.Group) bool {
	i, o, now := e.Icpt, e.Tr.Own, e.Now()
	every := config.Intercept.EveryFar
	if g.Dist < config.Intercept.Mid {
		every = config.Intercept.EveryMid
	}
	if g.Dist < config.Intercept.Near {
		every = config.Intercept.EveryNear
	}
	since := now.Sub(i.at)
	h := e.pointAt(g)
	switch {
	case math.Abs(geo.AngDiff(h, o.Trk)) > 12 && since > every/2:
		i.Hdg, i.at = h, now
		e.Say(p, "", "", "%s, target group %s, %s", e.vectorTo(o, h), phrase.Miles(g.Dist), model.Thousands(g.Lead.AltFt))
		return true
	case since > every:
		i.Hdg, i.at = h, now
		if i.bogey && g.Dist < config.Intercept.Identify {
			e.Say(p, "", "", "target group %s, %s, %s, report identified", phrase.Clock(g.Lead.Pos.Sub(o.Pos).Hdg(), o.Trk), phrase.Miles(g.Dist), model.Thousands(g.Lead.AltFt))
			return true
		}
		e.Say(p, "", "", "target group %s", e.Braa(*g))
		return true
	}
	return false
}

// splashed: what comes next after a kill is called.
func (e *Intercept) splashed(p *model.Pilot) {
	s := "copy splash"
	if e.Icpt != nil {
		if e.groupOf(e.Icpt.id) == nil || e.F.Local(e.Icpt.lat, e.Icpt.lon).Sub(e.Tr.Own.Pos).Len() > config.Intercept.Resume {
			e.Icpt = nil
		} else if g := e.groupOf(e.Icpt.id); g.N > 1 {
			s += fmt.Sprintf(", %d contacts remaining, %s", g.N-1, "group "+e.Braa(*g))
		}
	}
	e.Say(p, "", "", "%s", s)
}
