package tactical

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tower"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

// AwacsDesk answers the requests made to the AWACS.
type AwacsDesk struct {
	*desk.Desk
	Diverts   *tower.Diverts
	Wing      *tower.Wing
	Ranges    *Ranges
	Raids     *Raids
	Intercept *Intercept
	Tasks     *Tasks
}

var (
	reDeclare = regexp.MustCompile(`\b(\d{3})\b(?: (?:for|at|by|4))? ?(\d{1,3})\b`)
)

// Answer replies to a request made to the AWACS.
func (e *AwacsDesk) Answer(p *model.Pilot, in, norm string) {
	o := e.Tr.Own
	if o == nil {
		e.Say(p, "", "", "negative radar contact, say your position")
		return
	}
	if e.Raids.raidAsk(p, in, norm) || e.Raids.samAsk(p, in, norm) || e.Intercept.icptAsk(p, in, norm) || e.Tasks.missionAsk(p, in, norm) || e.Ranges.ops(p, in, norm) || e.navAsk(p, in) {
		return
	}
	if !e.Tr.SeesOthers {
		// The server hides positions: do not announce an empty sky.
		e.Say(p, "", "", "radar contact, no picture available, vector to home plate available")
		return
	}
	all := e.Groups(config.Awacs.Radar)
	var foe []model.Group
	for _, g := range all {
		if g.Side == "hostile" || g.Side == "bogey" {
			foe = append(foe, g)
		}
	}
	switch in {
	case "tanker":
		e.Wing.Join(p)
	case "declare":
		e.declare(p, all, norm)
	case "dope":
		e.dope(p, foe)
	default: // picture, check-in on the frequency
		e.tellPicture(p, in, foe)
	}
}

// navAsk handles what does not need the air picture: bearings, diversion, end of a task.
func (e *AwacsDesk) navAsk(p *model.Pilot, in string) bool {
	switch in {
	case "home", "alpha", "mother":
		e.bearing(p, in)
	case "divert":
		o := e.Tr.Own
		f, _ := e.Diverts.Divert(o, nil)
		e.Say(p, "", "", "%s", e.Diverts.DivertText(f, o))
	case "fueled":
		p.Tank = ""
		e.Say(p, "", "", "copy refuel complete, resume own navigation")
	case "splash":
		e.Intercept.splashed(p)
	case "leave":
		p.Contacted = false
		e.Say(p, "", "", "roger, good day")
	default:
		return false
	}
	return true
}

// bearing gives the way to the airfield or the ship, or the position from there ("alpha").
func (e *AwacsDesk) bearing(p *model.Pilot, in string) {
	o := e.Tr.Own
	pos, name := e.F.Center(), e.F.Name
	if in == "mother" || in == "home" && e.CV.Phase != "" {
		c := e.Ship()
		if c == nil {
			e.Say(p, "", "", "negative contact with the carrier")
			return
		}
		pos, name = c.Pos, "mother"
	}
	if in == "alpha" {
		v := o.Pos.Sub(pos)
		e.Say(p, "", "", "from %s, %s, %s", name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
		return
	}
	v := pos.Sub(o.Pos)
	e.Say(p, "", "", "%s bears %s, %s", name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
}

// declare says who the group at the position given is; without a position, the nearest
// group ahead.
func (e *AwacsDesk) declare(p *model.Pilot, all []model.Group, norm string) {
	o := e.Tr.Own
	at, asked, bd := o.Pos.Add(geo.DirVec(o.Trk).Mul(config.Awacs.DeclareAhead)), false, config.Awacs.DeclareWithin
	if m := reDeclare.FindStringSubmatch(norm); m != nil {
		b, _ := strconv.ParseFloat(m[1], 64)
		r, _ := strconv.ParseFloat(m[2], 64)
		at, asked, bd = o.Pos.Add(geo.DirVec(b+e.F.MagVar).Mul(r*geo.Nm)), true, config.Awacs.DeclareNear
	}
	best := -1
	for i, g := range all {
		if !asked && math.Abs(geo.AngDiff(g.Lead.Pos.Sub(o.Pos).Hdg(), o.Trk)) > 60 {
			continue
		}
		if d := g.Lead.Pos.Sub(at).Len(); d < bd {
			best, bd = i, d
		}
	}
	if best < 0 {
		e.Say(p, "", "", "clean")
		return
	}
	e.Say(p, "", "", "%s, %s", all[best].Side, "group "+e.Braa(all[best]))
}

// dope gives the nearest group.
func (e *AwacsDesk) dope(p *model.Pilot, foe []model.Group) {
	if len(foe) == 0 {
		e.Say(p, "", "", "clean")
		return
	}
	e.Say(p, "", "", "group %s", e.Braa(foe[0]))
	p.Told["group"+foe[0].Lead.ID] = e.Now()
}

// tellPicture describes the three nearest groups.
func (e *AwacsDesk) tellPicture(p *model.Pilot, in string, foe []model.Group) {
	pre := ""
	if in == "checkin" {
		pre = "radar contact, "
	}
	if len(foe) == 0 {
		e.Say(p, "", "", "%spicture clean", pre)
		return
	}
	s := []string{fmt.Sprintf("%d group%s", len(foe), map[bool]string{true: "s"}[len(foe) > 1])}
	for i, g := range foe[:min(3, len(foe))] {
		s = append(s, []string{"first", "second", "third"}[i]+" group "+e.Braa(g))
	}
	e.Say(p, "", "", "%s%s", pre, strings.Join(s, ", "))
}

// AwacsWatch announces an approaching threat on its own.
func (e *AwacsDesk) AwacsWatch(p *model.Pilot, quiet bool) {
	o := e.Tr.Own
	if !quiet || o.Ground || !e.Tr.SeesOthers {
		return
	}
	if e.Wing.JoinWatch(p, quiet) || e.Intercept.icptWatch(p, quiet) || e.Raids.raidWatch(p, quiet) || e.Raids.routeTurn(p, quiet) || e.Raids.samWatch(p, quiet) {
		return
	}
	for _, g := range e.Groups(config.Awacs.Threat) {
		if g.Side != "hostile" || e.Intercept.Icpt != nil && g.Lead.Pos.Sub(e.F.Local(e.Intercept.Icpt.lat, e.Intercept.Icpt.lon)).Len() < config.Awacs.SameTarget {
			continue
		}
		if a := desk.Aspect(g.Lead, o.Pos); a != "hot" && g.Dist > config.Awacs.ColdThreat {
			continue
		}
		if e.Once(p, "group"+g.Lead.ID, config.Awacs.ThreatEvery) {
			e.Say(p, "", "", "threat, group %s", e.Braa(g))
			return
		}
	}
}
