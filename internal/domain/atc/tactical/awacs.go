package tactical

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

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

func (e *AwacsDesk) Answer(p *model.Pilot, in, norm string) {
	o := e.Tr.Own
	if o == nil {
		e.Say(p, "", "", "negative radar contact, say your position")
		return
	}
	if e.Raids.raidAsk(p, in, norm) || e.Raids.samAsk(p, in, norm) || e.Intercept.icptAsk(p, in, norm) || e.Tasks.missionAsk(p, in, norm) || e.Ranges.ops(p, in, norm) {
		return
	}
	blind := !e.Tr.SeesOthers
	switch in {
	case "home", "alpha", "mother":
		pos, name := e.F.Center(), e.F.Name
		if in == "mother" || in == "home" && e.CV.Phase != "" {
			if c := e.Ship(); c != nil {
				pos, name = c.Pos, "mother"
			} else {
				e.Say(p, "", "", "negative contact with the carrier")
				return
			}
		}
		if in == "alpha" {
			v := o.Pos.Sub(pos)
			e.Say(p, "", "", "from %s, %s, %s", name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
			return
		}
		v := pos.Sub(o.Pos)
		e.Say(p, "", "", "%s bears %s, %s", name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
		return
	case "divert":
		f, _ := e.Diverts.Divert(o, nil)
		e.Say(p, "", "", "%s", e.Diverts.DivertText(f, o))
		return
	case "fueled":
		p.Tank = ""
		e.Say(p, "", "", "copy refuel complete, resume own navigation")
		return
	case "splash":
		e.Intercept.splashed(p)
		return
	case "leave":
		p.Contacted = false
		e.Say(p, "", "", "roger, good day")
		return
	}
	if blind {
		// The server hides positions: do not announce an empty sky.
		e.Say(p, "", "", "radar contact, no picture available, vector to home plate available")
		return
	}
	all := e.Groups(150 * geo.Nm)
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
		at, asked := o.Pos.Add(geo.DirVec(o.Trk).Mul(20*geo.Nm)), false
		if m := reDeclare.FindStringSubmatch(norm); m != nil {
			b, _ := strconv.ParseFloat(m[1], 64)
			r, _ := strconv.ParseFloat(m[2], 64)
			at, asked = o.Pos.Add(geo.DirVec(b+e.F.MagVar).Mul(r*geo.Nm)), true
		}
		best, bd := -1, 10*geo.Nm
		if !asked { // without a position: the nearest group ahead
			bd = 60 * geo.Nm
		}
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
	case "dope":
		if len(foe) == 0 {
			e.Say(p, "", "", "clean")
			return
		}
		e.Say(p, "", "", "group %s", e.Braa(foe[0]))
		p.Told["group"+foe[0].Lead.ID] = e.Now()
	default: // picture, check-in on the frequency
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
	for _, g := range e.Groups(35 * geo.Nm) {
		if g.Side != "hostile" || e.Intercept.Icpt != nil && g.Lead.Pos.Sub(e.Intercept.Icpt.last).Len() < 4*geo.Nm {
			continue
		}
		if a := desk.Aspect(g.Lead, o.Pos); a != "hot" && g.Dist > 12*geo.Nm {
			continue
		}
		if e.Once(p, "group"+g.Lead.ID, 90*time.Second) {
			e.Say(p, "", "", "threat, group %s", e.Braa(g))
			return
		}
	}
}
