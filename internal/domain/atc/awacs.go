package atc

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// AWACS: "bogey dope", "picture", "declare", headings home and alerts. Formats:
// ALSSA Brevity and ACC, distances in nautical miles, magnetic headings.

// group gathers nearby aircraft of the same side.
type group struct {
	lead *traffic.Track
	n    int
	side string // "hostile", "bogey" or "friendly"
	dist float64
}

// sideOf classifies an aircraft seen by the radar.
func (e *Engine) sideOf(t *traffic.Track) string {
	own := e.Tr.Own
	switch {
	case own == nil || t.Side == "" || own.Side == "":
		return "bogey"
	case t.Side == own.Side:
		return "friendly"
	case t.Side == "neutral":
		return "neutral"
	}
	return "hostile"
}

// groups gathers the airborne traffic, from nearest to furthest from your aircraft.
func (e *Engine) groups(within float64) []group {
	o := e.Tr.Own
	if o == nil {
		return nil
	}
	var in []*traffic.Track
	for _, t := range e.Tr.List() {
		if t.Ground || t.GS < 60 || t.Pos.Sub(o.Pos).Len() > within {
			continue
		}
		in = append(in, t)
	}
	sort.SliceStable(in, func(i, j int) bool { return in[i].Pos.Sub(o.Pos).Len() < in[j].Pos.Sub(o.Pos).Len() })
	var l []group
next:
	for _, t := range in {
		s := e.sideOf(t)
		for i := range l {
			if g := &l[i]; g.side == s && g.lead.Pos.Sub(t.Pos).Len() < 3*geo.Nm && math.Abs(g.lead.AltFt-t.AltFt) < 10000 {
				g.n++
				continue next
			}
		}
		l = append(l, group{t, 1, s, t.Pos.Sub(o.Pos).Len()})
	}
	return l
}

func thousands(ft float64) string {
	if ft < 950 {
		return fmt.Sprintf("%d feet", max(100, phrase.Round(ft, 100)))
	}
	return fmt.Sprintf("%d thousand", max(1, phrase.Round(ft, 1000)/1000))
}

// aspect says how the group presents itself to your aircraft.
func aspect(t *traffic.Track, own geo.Vec) string {
	a := math.Abs(geo.AngDiff(t.Trk, own.Sub(t.Pos).Hdg()))
	c := phrase.Cardinal(t.Trk)
	switch {
	case a <= 20:
		return "hot"
	case a < 70:
		return "flank " + c
	case a <= 110:
		return "beam " + c
	}
	return "drag " + c
}

var ReExact = regexp.MustCompile(`(?i)^(mig|su|tu|f|jf|a|av|il|j|h|l)[-_ ]?(\d{1,3})`)

// exactType names the aircraft with its number when the type gives it.
func exactType(t string) string {
	m := ReExact.FindStringSubmatch(t)
	if m == nil {
		return traffic.SpokenType(t)
	}
	n := strings.ToUpper(m[1])
	switch n {
	case "MIG":
		n = "MiG"
	case "SU", "TU", "IL":
		n = n[:1] + strings.ToLower(n[1:])
	}
	return n + "-" + m[2]
}

func (e *Engine) braa(g group) string {
	o, t := e.Tr.Own, g.lead
	v := t.Pos.Sub(o.Pos)
	s := fmt.Sprintf("BRAA %s, %s, %s, %s, %s", e.Mag(v.Hdg()), phrase.Miles(v.Len()), thousands(t.AltFt), aspect(t, o.Pos), g.side)
	if g.n > 1 {
		s += fmt.Sprintf(", %d contacts", g.n)
	}
	if n := exactType(t.Type); g.side != "bogey" && n != "" && n != "aircraft" {
		s += ", " + n
	}
	return s
}

var (
	reDeclare = regexp.MustCompile(`\b(\d{3})\b(?: (?:for|at|by|4))? ?(\d{1,3})\b`)
	ReTanker  = regexp.MustCompile(`(?i)kc-?130|kc-?135|kc_?10|il-?78|tanker|a330`)
)

func (e *Engine) awacs(p *Pilot, in, norm string) {
	o := e.Tr.Own
	if o == nil {
		e.say(p, "", "", "negative radar contact, say your position")
		return
	}
	if e.raidAsk(p, in, norm) || e.samAsk(p, in, norm) || e.icptAsk(p, in, norm) || e.missionAsk(p, in, norm) || e.ops(p, in, norm) {
		return
	}
	blind := !e.Tr.SeesOthers
	switch in {
	case "home", "alpha", "mother":
		pos, name := e.F.Center(), e.F.Name
		if in == "mother" || in == "home" && e.CV.Phase != "" {
			if c := e.carrier(); c != nil {
				pos, name = c.Pos, "mother"
			} else {
				e.say(p, "", "", "negative contact with the carrier")
				return
			}
		}
		if in == "alpha" {
			v := o.Pos.Sub(pos)
			e.say(p, "", "", "from %s, %s, %s", name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
			return
		}
		v := pos.Sub(o.Pos)
		e.say(p, "", "", "%s bears %s, %s", name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
		return
	case "divert":
		f, _ := e.divert(o, nil)
		e.say(p, "", "", "%s", e.divertText(f, o))
		return
	case "fueled":
		p.Tank = ""
		e.say(p, "", "", "copy refuel complete, resume own navigation")
		return
	case "splash":
		e.splashed(p)
		return
	case "leave":
		p.Contacted = false
		e.say(p, "", "", "roger, good day")
		return
	}
	if blind {
		// The server hides positions: do not announce an empty sky.
		e.say(p, "", "", "radar contact, no picture available, vector to home plate available")
		return
	}
	all := e.groups(150 * geo.Nm)
	var foe []group
	for _, g := range all {
		if g.side == "hostile" || g.side == "bogey" {
			foe = append(foe, g)
		}
	}
	switch in {
	case "tanker":
		e.join(p)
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
			if !asked && math.Abs(geo.AngDiff(g.lead.Pos.Sub(o.Pos).Hdg(), o.Trk)) > 60 {
				continue
			}
			if d := g.lead.Pos.Sub(at).Len(); d < bd {
				best, bd = i, d
			}
		}
		if best < 0 {
			e.say(p, "", "", "clean")
			return
		}
		e.say(p, "", "", "%s, %s", all[best].side, "group "+e.braa(all[best]))
	case "dope":
		if len(foe) == 0 {
			e.say(p, "", "", "clean")
			return
		}
		e.say(p, "", "", "group %s", e.braa(foe[0]))
		p.Told["group"+foe[0].lead.ID] = e.Now()
	default: // picture, check-in on the frequency
		pre := ""
		if in == "checkin" {
			pre = "radar contact, "
		}
		if len(foe) == 0 {
			e.say(p, "", "", "%spicture clean", pre)
			return
		}
		s := []string{fmt.Sprintf("%d group%s", len(foe), map[bool]string{true: "s"}[len(foe) > 1])}
		for i, g := range foe[:min(3, len(foe))] {
			s = append(s, []string{"first", "second", "third"}[i]+" group "+e.braa(g))
		}
		e.say(p, "", "", "%s%s", pre, strings.Join(s, ", "))
	}
}

// awacsWatch announces an approaching threat on its own.
func (e *Engine) awacsWatch(p *Pilot, quiet bool) {
	o := e.Tr.Own
	if !quiet || o.Ground || !e.Tr.SeesOthers {
		return
	}
	if e.joinWatch(p, quiet) || e.icptWatch(p, quiet) || e.raidWatch(p, quiet) || e.routeTurn(p, quiet) || e.samWatch(p, quiet) {
		return
	}
	for _, g := range e.groups(35 * geo.Nm) {
		if g.side != "hostile" || e.Icpt != nil && g.lead.Pos.Sub(e.Icpt.last).Len() < 4*geo.Nm {
			continue
		}
		if a := aspect(g.lead, o.Pos); a != "hot" && g.dist > 12*geo.Nm {
			continue
		}
		if e.Once(p, "group"+g.lead.ID, 90*time.Second) {
			e.say(p, "", "", "threat, group %s", e.braa(g))
			return
		}
	}
}
