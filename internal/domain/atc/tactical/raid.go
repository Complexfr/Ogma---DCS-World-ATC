package tactical

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

var reMinutes = regexp.MustCompile(`\b(?:in|target|tot|time) (\d{1,2})\b|\b(\d{1,2}) (?:minutes?|mikes?|mike)\b`)

// strikePoint: the raid target, otherwise the JTAC's or the nearest enemy group.
func (e *Raids) strikePoint() (geo.Vec, string, bool) {
	if r := e.Air.Raid; r != nil && !r.Over && r.Map == e.F.Map {
		return e.F.Local(r.Lat, r.Lon), "the target", true
	}
	if e.Cas != nil {
		return e.Cas.Pos, "the target", true
	}
	if c := e.nearFoe(); c != nil {
		return c.Pos, "the target", true
	}
	return geo.Vec{}, "", false
}

// nearFoe is the nearest enemy ground group, at any known distance.
func (e *Raids) nearFoe() *model.Cluster {
	if c := e.Target(); c != nil {
		return c
	}
	o, l := e.Tr.Own, e.GroundTargets(true)
	if o == nil || len(l) == 0 {
		return nil
	}
	b := l[0]
	for _, t := range l {
		if t.Pos.Sub(o.Pos).Len() < b.Pos.Sub(o.Pos).Len() {
			b = t
		}
	}
	return &model.Cluster{Pos: b.Pos, Alt: b.AltFt, List: []*traffic.Track{b}}
}

func (e *Raids) hhmmss(t time.Time) string {
	c := e.Clock(t)
	if c.Second() == 0 {
		return c.Format("1504")
	}
	return c.Format("1504") + " and " + strconv.Itoa(c.Second()) + " seconds"
}

func (e *Raids) Slot() *desk.RaidSlot {
	if e.Air.Raid == nil {
		return nil
	}
	for _, s := range e.Air.Raid.Slots {
		if s.E == e.State {
			return s
		}
	}
	return nil
}

// raidAsk handles raid requests made to the AWACS.
func (e *Raids) raidAsk(p *model.Pilot, in, norm string) bool {
	r := e.Air.Raid
	live := r != nil && !r.Over && r.Map == e.F.Map
	switch in {
	case "raid":
		if !live {
			at, _, ok := e.strikePoint()
			if !ok {
				e.Say(p, "", "", "no target available, mark one on the map")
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
			e.Say(p, "", "", "no raid planned, say request raid and time on target")
			return true
		}
		e.raidJoin(p, norm)
	case "raidabort":
		if !live {
			return false
		}
		e.RaidStop()
	case "raidin":
		if s := e.Slot(); live && s != nil && !s.Done {
			s.Pushed = true
			e.Say(p, "", "", "copy push, time on target %s", e.hhmmss(s.Tot))
			return true
		}
		return false
	default:
		return false
	}
	return true
}

func (e *Raids) NewRaid(lat, lon float64, minutes int, name string) {
	t := e.Now().Add(time.Duration(minutes) * time.Minute)
	if s := e.Clock(t).Second(); s != 0 { // round minute in mission time
		t = t.Add(time.Duration(60-s) * time.Second)
	}
	e.Air.Raid = &desk.Raid{Map: e.F.Map, Name: name, Lat: lat, Lon: lon, TOT: t}
}

func (e *Raids) raidJoin(p *model.Pilot, norm string) {
	r := e.Air.Raid
	role := ""
	for _, x := range desk.RaidRoles {
		if x.Re.MatchString(norm) {
			role = x.Name
		}
	}
	s := e.Slot()
	if s == nil {
		s = &desk.RaidSlot{E: e.State, Role: "strike", Block: 14 + 2*len(r.Slots), Abort: e.raidAbort}
		r.Slots = append(r.Slots, s)
	}
	if role != "" {
		s.Role = role
	}
	r.Plan()
	e.Say(p, "", "", "%s", e.raidText(r, s))
}

// need is the ground speed required to be on time, in knots.
func (e *Raids) RaidSpeed(r *desk.Raid, s *desk.RaidSlot) (dist, kts, left float64) {
	dist = e.F.Local(r.Lat, r.Lon).Sub(e.Tr.Own.Pos).Len()
	left = s.Tot.Sub(e.Now()).Seconds()
	return dist, dist / math.Max(left, 1) / geo.Kt, left
}

func (e *Raids) raidText(r *desk.Raid, s *desk.RaidSlot) string {
	o := e.Tr.Own
	v := e.F.Local(r.Lat, r.Lon).Sub(o.Pos)
	t := fmt.Sprintf("raid as %s, target bears %s, %s, time on target %s, altitude block %d to %d thousand", s.Role, e.Mag(v.Hdg()), phrase.Miles(v.Len()), e.hhmmss(s.Tot), s.Block, s.Block+1)
	if len(r.Slots) > 1 {
		t += fmt.Sprintf(", %d flights in the package", len(r.Slots))
	}
	_, kts, left := e.RaidSpeed(r, s)
	push := left - v.Len()/(config.Raid.Cruise*geo.Kt)
	switch {
	case left <= 0:
		t += ", time already passed, proceed when able"
	case kts > 600:
		t += fmt.Sprintf(", unable to make the time, you will be %d minutes late", int(math.Ceil((v.Len()/(config.Raid.Cruise*geo.Kt)-left)/60)))
	case push > 60 && !o.Ground:
		t += fmt.Sprintf(", hold, push in %d minutes", int(math.Round(push/60)))
	case push > 60:
		t += fmt.Sprintf(", be on your way in %d minutes", int(math.Round(push/60)))
	default:
		t += fmt.Sprintf(", push now, %d knots over the ground", phrase.Round(kts, 10))
	}
	return t
}

// raidAbort recalls the player of this engine.
func (e *Raids) raidAbort() {
	if p := e.Side[station.Awacs]; p != nil {
		e.Say(p, "", "", "raid cancelled, abort, abort, abort, return to base")
	}
}

func (e *Raids) RaidStop() {
	r := e.Air.Raid
	r.Over = true
	for _, s := range r.Slots {
		if !s.Done && s.Abort != nil {
			s.Abort()
		}
	}
}

// raidWatch orders the push, then corrects the speed.
func (e *Raids) raidWatch(p *model.Pilot, quiet bool) bool {
	r, s, o, now := e.Air.Raid, e.Slot(), e.Tr.Own, e.Now()
	if !e.raidOn(r, s) || o == nil || !quiet {
		return false
	}
	d, kts, left := e.RaidSpeed(r, s)
	switch {
	case d < config.Raid.AtHold && !o.Ground && left < 240:
		s.Done = true
		e.overTarget(p, left)
		return true
	case left < -600:
		s.Done = true
		return false
	case o.Ground || left <= 30:
		return false
	case !s.Pushed && left < d/(config.Raid.Cruise*geo.Kt):
		s.Pushed, s.At = true, now
		v := e.F.Local(r.Lat, r.Lon).Sub(o.Pos)
		e.Say(p, "", "", "push, push, push, target heading %s, %s, %d knots over the ground", e.Mag(v.Hdg()), phrase.Miles(v.Len()), phrase.Round(kts, 10))
		return true
	case s.Pushed && now.Sub(s.At) > config.Raid.SpeedEvery && d > config.Raid.SpeedUntil:
		return e.correctSpeed(p, s, d/(math.Max(o.GS, 200)*geo.Kt)-left, kts)
	}
	return false
}

// raidOn says whether the player still has a target to reach, on this map.
func (e *Raids) raidOn(r *desk.Raid, s *desk.RaidSlot) bool {
	return r != nil && !r.Over && s != nil && !s.Done && r.Map == e.F.Map
}

// overTarget says how punctual the arrival is. left: seconds before the time on target.
func (e *Raids) overTarget(p *model.Pilot, left float64) {
	late := int(math.Round(-left/5)) * 5
	switch {
	case late > 20:
		e.Say(p, "", "", "on target %d seconds late", late)
	case late < -20:
		e.Say(p, "", "", "on target %d seconds early", -late)
	default:
		e.Say(p, "", "", "on target on time")
	}
}

// correctSpeed gives the speed that brings the aircraft on time. off: seconds of delay,
// negative if early; kts: speed needed. False if there is nothing to correct.
func (e *Raids) correctSpeed(p *model.Pilot, s *desk.RaidSlot, off, kts float64) bool {
	if math.Abs(off) < 20 {
		return false
	}
	s.At = e.Now()
	switch {
	case off > 0 && kts > 620:
		e.Say(p, "", "", "you are %d seconds late, unable to recover, continue at best speed", phrase.Round(off, 10))
	case off > 0:
		e.Say(p, "", "", "you are %d seconds late, increase speed %d knots over the ground", phrase.Round(off, 10), phrase.Round(kts, 10))
	case kts < 260:
		e.Say(p, "", "", "you are %d seconds early, make a turn to lose time", phrase.Round(-off, 10))
	default:
		e.Say(p, "", "", "you are %d seconds early, reduce speed %d knots over the ground", phrase.Round(-off, 10), phrase.Round(kts, 10))
	}
	return true
}
