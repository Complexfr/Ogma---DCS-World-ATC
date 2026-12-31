package atc

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Group raid: one target, one time on target, one slot and one altitude block per
// flight. Common to all players in Shared mode.

type Raid struct {
	Map      string
	Name     string
	Lat, Lon float64
	TOT      time.Time
	Slots    []*raidSlot
	Over     bool
}

type raidSlot struct {
	E      *Engine
	Role   string
	Tot    time.Time
	Block  int // thousands of feet, bottom of the block
	pushed bool
	done   bool
	at     time.Time // last reminder
}

const raidGap = time.Minute

var raidRoles = []struct {
	name string
	off  time.Duration // offset from the time on target
	re   *regexp.Regexp
}{
	{"escort", -3 * time.Minute, regexp.MustCompile(`\b(escort|sweep|cap|fighter)\b`)},
	{"suppression", -2 * time.Minute, regexp.MustCompile(`\b(sead|seed|suppression|weasel|harm)\b`)},
	{"strike", 0, regexp.MustCompile(`\b(strike|striker|bomber|attack)\b`)},
}

var reMinutes = regexp.MustCompile(`\b(?:in|target|tot|time) (\d{1,2})\b|\b(\d{1,2}) (?:minutes?|mikes?|mike)\b`)

// strikePoint: the raid target, otherwise the JTAC's or the nearest enemy group.
func (e *Engine) strikePoint() (geo.Vec, string, bool) {
	if r := e.Air.Raid; r != nil && !r.Over && r.Map == e.F.Map {
		return e.F.Local(r.Lat, r.Lon), "the target", true
	}
	if e.Cas != nil {
		return e.Cas.pos, "the target", true
	}
	if c := e.nearFoe(); c != nil {
		return c.pos, "the target", true
	}
	return geo.Vec{}, "", false
}

// nearFoe is the nearest enemy ground group, at any known distance.
func (e *Engine) nearFoe() *cluster {
	if c := e.target(); c != nil {
		return c
	}
	o, l := e.Tr.Own, e.ground(true)
	if o == nil || len(l) == 0 {
		return nil
	}
	b := l[0]
	for _, t := range l {
		if t.Pos.Sub(o.Pos).Len() < b.Pos.Sub(o.Pos).Len() {
			b = t
		}
	}
	return &cluster{pos: b.Pos, alt: b.AltFt, list: []*traffic.Track{b}}
}

func (e *Engine) hhmmss(t time.Time) string {
	c := e.Clock(t)
	if c.Second() == 0 {
		return c.Format("1504")
	}
	return c.Format("1504") + " and " + strconv.Itoa(c.Second()) + " seconds"
}

func (e *Engine) Slot() *raidSlot {
	if e.Air.Raid == nil {
		return nil
	}
	for _, s := range e.Air.Raid.Slots {
		if s.E == e {
			return s
		}
	}
	return nil
}

// raidAsk handles raid requests made to the AWACS.
func (e *Engine) raidAsk(p *Pilot, in, norm string) bool {
	r := e.Air.Raid
	live := r != nil && !r.Over && r.Map == e.F.Map
	switch in {
	case "raid":
		if !live {
			at, _, ok := e.strikePoint()
			if !ok {
				e.say(p, "", "", "no target available, mark one on the map")
				return true
			}
			min := 15
			if m := reMinutes.FindStringSubmatch(norm); m != nil {
				min, _ = strconv.Atoi(m[1] + m[2])
				min = max(min, 3)
			}
			lat, lon := e.F.Geo(at)
			e.NewRaid(lat, lon, min, "")
		}
		e.raidJoin(p, norm)
	case "tot":
		if !live {
			e.say(p, "", "", "no raid planned, say request raid and time on target")
			return true
		}
		e.raidJoin(p, norm)
	case "raidabort":
		if !live {
			return false
		}
		e.RaidStop()
	case "raidin":
		if s := e.Slot(); live && s != nil && !s.done {
			s.pushed = true
			e.say(p, "", "", "copy push, time on target %s", e.hhmmss(s.Tot))
			return true
		}
		return false
	default:
		return false
	}
	return true
}

func (e *Engine) NewRaid(lat, lon float64, minutes int, name string) {
	t := e.Now().Add(time.Duration(minutes) * time.Minute)
	if s := e.Clock(t).Second(); s != 0 { // round minute in mission time
		t = t.Add(time.Duration(60-s) * time.Second)
	}
	e.Air.Raid = &Raid{Map: e.F.Map, Name: name, Lat: lat, Lon: lon, TOT: t}
}

func (e *Engine) raidJoin(p *Pilot, norm string) {
	r := e.Air.Raid
	role := ""
	for _, x := range raidRoles {
		if x.re.MatchString(norm) {
			role = x.name
		}
	}
	s := e.Slot()
	if s == nil {
		s = &raidSlot{E: e, Role: "strike", Block: 14 + 2*len(r.Slots)}
		r.Slots = append(r.Slots, s)
	}
	if role != "" {
		s.Role = role
	}
	r.Plan()
	e.say(p, "", "", "%s", e.raidText(r, s))
}

// Plan gives everyone a slot: escort and suppression before the strikers, one
// minute between two flights with the same role.
func (r *Raid) Plan() {
	n := map[string]int{}
	for _, s := range r.Slots {
		for _, x := range raidRoles {
			if x.name == s.Role {
				s.Tot = r.TOT.Add(x.off)
				if s.Role == "strike" {
					s.Tot = s.Tot.Add(time.Duration(n[s.Role]) * raidGap)
				}
				n[s.Role]++
			}
		}
	}
}

// need is the ground speed required to be on time, in knots.
func (e *Engine) RaidSpeed(r *Raid, s *raidSlot) (dist, kts, left float64) {
	dist = e.F.Local(r.Lat, r.Lon).Sub(e.Tr.Own.Pos).Len()
	left = s.Tot.Sub(e.Now()).Seconds()
	return dist, dist / math.Max(left, 1) / geo.Kt, left
}

const raidCruise = 420.0 // reference ground speed, knots

func (e *Engine) raidText(r *Raid, s *raidSlot) string {
	o := e.Tr.Own
	v := e.F.Local(r.Lat, r.Lon).Sub(o.Pos)
	t := fmt.Sprintf("raid as %s, target bears %s, %s, time on target %s, altitude block %d to %d thousand", s.Role, e.Mag(v.Hdg()), phrase.Miles(v.Len()), e.hhmmss(s.Tot), s.Block, s.Block+1)
	if len(r.Slots) > 1 {
		t += fmt.Sprintf(", %d flights in the package", len(r.Slots))
	}
	_, kts, left := e.RaidSpeed(r, s)
	push := left - v.Len()/(raidCruise*geo.Kt)
	switch {
	case left <= 0:
		t += ", time already passed, proceed when able"
	case kts > 600:
		t += fmt.Sprintf(", unable to make the time, you will be %d minutes late", int(math.Ceil((v.Len()/(raidCruise*geo.Kt)-left)/60)))
	case push > 60 && !o.Ground:
		t += fmt.Sprintf(", hold, push in %d minutes", int(math.Round(push/60)))
	case push > 60:
		t += fmt.Sprintf(", be on your way in %d minutes", int(math.Round(push/60)))
	default:
		t += fmt.Sprintf(", push now, %d knots over the ground", phrase.Round(kts, 10))
	}
	return t
}

func (e *Engine) RaidStop() {
	r := e.Air.Raid
	r.Over = true
	for _, s := range r.Slots {
		if p := s.E.Side[station.Awacs]; p != nil && !s.done {
			s.E.say(p, "", "", "raid cancelled, abort, abort, abort, return to base")
		}
	}
}

// raidWatch orders the push, then corrects the speed.
func (e *Engine) raidWatch(p *Pilot, quiet bool) bool {
	r, s, o, now := e.Air.Raid, e.Slot(), e.Tr.Own, e.Now()
	if r == nil || r.Over || s == nil || s.done || r.Map != e.F.Map || o == nil || !quiet {
		return false
	}
	d, kts, left := e.RaidSpeed(r, s)
	switch {
	case d < 3*geo.Nm && !o.Ground && left < 240:
		s.done = true
		late := int(math.Round(-left/5)) * 5
		switch {
		case late > 20:
			e.say(p, "", "", "on target %d seconds late", late)
		case late < -20:
			e.say(p, "", "", "on target %d seconds early", -late)
		default:
			e.say(p, "", "", "on target on time")
		}
		return true
	case left < -600:
		s.done = true
		return false
	case o.Ground || left <= 30:
		return false
	case !s.pushed && left < d/(raidCruise*geo.Kt):
		s.pushed, s.at = true, now
		v := e.F.Local(r.Lat, r.Lon).Sub(o.Pos)
		e.say(p, "", "", "push, push, push, target heading %s, %s, %d knots over the ground", e.Mag(v.Hdg()), phrase.Miles(v.Len()), phrase.Round(kts, 10))
		return true
	case s.pushed && now.Sub(s.at) > 75*time.Second && d > 8*geo.Nm:
		eta := d / (math.Max(o.GS, 200) * geo.Kt)
		off := eta - left
		if math.Abs(off) < 20 {
			return false
		}
		s.at = now
		if off > 0 && kts > 620 {
			e.say(p, "", "", "you are %d seconds late, unable to recover, continue at best speed", phrase.Round(off, 10))
		} else if off > 0 {
			e.say(p, "", "", "you are %d seconds late, increase speed %d knots over the ground", phrase.Round(off, 10), phrase.Round(kts, 10))
		} else if kts < 260 {
			e.say(p, "", "", "you are %d seconds early, make a turn to lose time", phrase.Round(-off, 10))
		} else {
			e.say(p, "", "", "you are %d seconds early, reduce speed %d knots over the ground", phrase.Round(-off, 10), phrase.Round(kts, 10))
		}
		return true
	}
	return false
}
