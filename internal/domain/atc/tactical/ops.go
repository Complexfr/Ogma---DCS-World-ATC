package tactical

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

var (
	ReRange = regexp.MustCompile(`\brange control\b|^range\b`)
	ReJtac  = regexp.MustCompile(`\b(warrior|warriors|worrier|jtac|j tac)\b`)
)

var ReEject = regexp.MustCompile(`\b(eject\w*|bail\w*)\b`)

// degMin speaks a coordinate in degrees and decimal minutes.
func degMin(v float64, pos, neg string) string {
	w := pos
	if v < 0 {
		v, w = -v, neg
	}
	m := math.Round(v*60*1000) / 1000
	d := math.Floor(m / 60)
	return fmt.Sprintf("%s %d degrees %06.3f", w, int(d), m-d*60)
}

func (e *Ranges) Jtac(p *model.Pilot, in string) {
	o := e.Tr.Own
	if o == nil {
		e.Say(p, "", "", "no contact with you, say your position")
		return
	}
	switch in {
	case "leave":
		e.Cas = nil
		p.Contacted = false
		e.Say(p, "", "", "roger, thanks for the support, good day")
		return
	case "ack":
		return
	}
	if !e.Tr.SeesOthers {
		e.Say(p, "", "", "no eyes on target, unable to control") // the server hides the units
		return
	}
	if e.Cas == nil || in == "nine" {
		c := e.Target()
		if c == nil {
			e.Cas = nil
			e.Say(p, "", "", "no target within %s, remain on station", phrase.Miles(config.Awacs.TargetWithin))
			return
		}
		v := c.Pos.Sub(o.Pos)
		if in != "nine" {
			e.Say(p, "", "", "type 2 control, bomb on coordinates, target area bears %s, %s, say when ready for 9 line", e.Mag(v.Hdg()), phrase.Miles(v.Len()))
			return
		}
		e.Cas = &model.Cas{Pos: c.Pos, Desc: c.Describe(), N: len(c.List)}
		for _, t := range c.List {
			e.Cas.Ids = append(e.Cas.Ids, t.ID)
		}
		lat, lon := e.F.Geo(c.Pos)
		fr, _ := e.Friends(c.Pos)
		out := phrase.Cardinal(geo.Norm360(v.Hdg() + 90))
		e.Say(p, "", "", "lines 1 to 3 from the overhead, elevation %d feet, %s, %s, %s, no mark, %s, egress %s, read back elevation and coordinates, report in",
			phrase.Round(c.Alt, 10), e.Cas.Desc, degMin(lat, "north", "south"), degMin(lon, "east", "west"), fr, out)
		return
	}
	v := e.Cas.Pos.Sub(o.Pos)
	switch in {
	case "hot":
		fr, d := e.Friends(e.Cas.Pos)
		switch {
		case d < 500:
			e.Say(p, "", "", "abort, abort, abort, %s, danger close", fr)
		case v.Len() > config.Strike.FarTarget:
			e.Say(p, "", "", "continue, target %s, call in when closer", phrase.Miles(v.Len()))
		case v.Len() > config.Strike.AimedTarget && math.Abs(geo.AngDiff(v.Hdg(), o.Trk)) > 40:
			e.Say(p, "", "", "abort, abort, abort, you are not pointing at the target, target bears %s, %s", e.Mag(v.Hdg()), phrase.Miles(v.Len()))
		default:
			e.Cas.Hot = true
			e.Say(p, "", "", "cleared hot")
		}
	case "off":
		n := e.Alive()
		dead := e.Cas.N - n
		switch {
		case !e.Cas.Hot:
			e.Say(p, "", "", "roger, no clearance was given, report in")
		case n == 0:
			e.Say(p, "", "", "good effect on target, target destroyed, mission successful, say when ready for next target")
			e.Cas = nil
		case dead > 0:
			e.Say(p, "", "", "good effect, %d destroyed, %d remaining, cleared for immediate reattack, report in", dead, n)
			e.Cas.Hot = false
		default:
			e.Say(p, "", "", "no effect observed yet, reattack approved, report in")
			e.Cas.Hot = false
		}
	case "tally":
		e.Say(p, "", "", "that is your target, %s, report in", e.Cas.Desc)
	default: // where, no joy, contact regained
		e.Say(p, "", "", "from your position target bears %s, %s, %s, elevation as passed, report tally", e.Mag(v.Hdg()), phrase.Miles(v.Len()), e.Cas.Desc)
	}
}

// ---- Range --------------------------------------------------------------------

func (e *Ranges) rangeZone() *model.NoFly {
	o := e.Tr.Own
	var b *model.NoFly
	for i := range e.Zones.NoFly {
		z := &e.Zones.NoFly[i]
		if !z.Range || z.Map != e.F.Map {
			continue
		}
		if b == nil || e.F.Local(z.Lat, z.Lon).Sub(o.Pos).Len() < e.F.Local(b.Lat, b.Lon).Sub(o.Pos).Len() {
			b = z
		}
	}
	return b
}

// intruders counts the other aircraft in the range, outside the flight.
func (e *Ranges) intruders(z *model.NoFly) int {
	n, w := 0, map[string]bool{}
	if p := e.Pilots["own"]; p != nil {
		w = e.Wingmen(p)
	}
	for _, t := range e.Tr.List() {
		if !t.Ground && !w[t.ID] && e.Zones.InZone(*z, t.Pos, t.AltFt) {
			n++
		}
	}
	return n
}

func (e *Ranges) RangeCtl(p *model.Pilot, in string) {
	o := e.Tr.Own
	if o == nil {
		e.Say(p, "", "", "no contact with you, say your position")
		return
	}
	z := e.rangeZone()
	if in == "ack" {
		return
	}
	if z == nil {
		e.Say(p, "", "", "no range is open today")
		return
	}
	c := e.F.Local(z.Lat, z.Lon)
	v := c.Sub(o.Pos)
	switch in {
	case "leave":
		p.Ranged = false
		e.Say(p, "", "", "switches safe, leave the range heading %s, good day", e.Mag(geo.Norm360(v.Hdg()+180)))
	case "where":
		e.Say(p, "", "", "range %s bears %s, %s", z.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	case "hot":
		switch n := e.intruders(z); {
		case !p.Ranged:
			e.Say(p, "", "", "negative, continue dry, you are not cleared into the range")
		case n > 0:
			e.Say(p, "", "", "abort, abort, abort, %d aircraft in the range", n)
		case v.Len() > (z.Radius+5)*geo.Nm:
			e.Say(p, "", "", "continue, call in inside %d miles", int(z.Radius)+5)
		default:
			e.Say(p, "", "", "cleared hot")
		}
	case "score":
		e.sayScore(p)
	case "off":
		if e.Now().Sub(p.SpotAt) < config.Strike.SpotEvery {
			return // impact already called
		}
		e.Say(p, "", "", "roger, next pass at your discretion, call in, or report complete")
	default:
		if n := e.intruders(z); n > 0 {
			e.Say(p, "", "", "range %s occupied by %d aircraft, hold outside, 5 miles clear, report holding", z.Name, n)
			return
		}
		p.Ranged = true
		top := ""
		if z.Top > 0 {
			top = fmt.Sprintf(", %d feet or below", z.Top)
		}
		e.Say(p, "", "", "range %s is yours, bears %s, %s%s, master arm safe until inbound, call in on every pass", z.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()), top)
	}
}

// RangeWatch warns if someone enters during your pass.
func (e *Ranges) RangeWatch(p *model.Pilot, quiet bool) {
	if z := e.rangeZone(); p.Ranged && z != nil && quiet {
		if n := e.intruders(z); n > 0 && e.Once(p, "intruder", config.Strike.IntruderEvery) {
			e.Say(p, "", "", "cease fire, cease fire, %d aircraft entering the range, stay dry", n)
		}
	}
}

func (e *Ranges) scramble(p *model.Pilot, g model.Group) {
	p.Alert = false
	o := e.Tr.Own
	v := g.Lead.Pos.Sub(o.Pos)
	p.Told["group"+g.Lead.ID] = e.Now()
	go1 := ""
	if o.Ground {
		go1 = ", contact Tower for immediate departure"
	}
	e.Say(p, "", "", "scramble, scramble, scramble, vector %s, climb %s, target %s%s", e.Mag(v.Hdg()), model.Thousands(math.Max(20000, g.Lead.AltFt)), "group "+e.Braa(g), go1)
}

// AlertWatch orders the scramble when a threat approaches an alert aircraft.
func (e *Ranges) AlertWatch(p *model.Pilot, quiet bool) {
	if !p.Alert || !quiet || !e.Tr.SeesOthers {
		return
	}
	for _, g := range e.Foes(config.Intercept.Max) {
		if !strings.HasPrefix(desk.Aspect(g.Lead, e.Tr.Own.Pos), "drag") {
			e.scramble(p, g)
			return
		}
	}
}

func (e *Ranges) ops(p *model.Pilot, in, norm string) bool {
	o := e.Tr.Own
	switch in {
	case "alert":
		if l := e.Foes(config.Intercept.Max); len(l) > 0 && e.Tr.SeesOthers {
			e.scramble(p, l[0])
		} else if !e.Tr.SeesOthers {
			e.Say(p, "", "", "no picture available, unable to call a scramble")
		} else {
			p.Alert = true
			e.Say(p, "", "", "roger, alert 5, monitor this frequency, no tasking at this time")
		}
	case "rtb":
		p.Alert = false
		pos, name := e.F.Center(), e.F.Name
		if c := e.Ship(); c != nil && e.CV.Phase != "" {
			pos, name = c.Pos, "mother"
		}
		v := pos.Sub(o.Pos)
		s := fmt.Sprintf("return approved, safe corridor direct %s, heading %s, %s, 15 thousand or below, 350 knots maximum, master arm safe, %s", name, e.Mag(v.Hdg()), phrase.Miles(v.Len()), e.parrot())
		for _, g := range e.Foes(config.Strike.RtbThreat) {
			if desk.Aspect(g.Lead, o.Pos) == "hot" {
				s += ", caution, group trailing you, " + e.Braa(g)
				break
			}
		}
		e.Say(p, "", "", "%s", s)
	case "parrot":
		e.Say(p, "", "", "%s", e.parrot())
	case "bda":
		e.Say(p, "", "", "copy your report, passed to intelligence, say playtime remaining")
	case "playtime":
		e.Say(p, "", "", "copy playtime")
	case "ejected":
		e.MarkDown(o.Pos)
		v := o.Pos.Sub(e.F.Center())
		e.Say(p, "", "", "copy, survivor position marked, %s %s of %s, remain overhead if able", phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()), e.F.Name)
	case "survivor":
		d, ok := e.nearestDown(o.Pos)
		if !ok {
			e.Say(p, "", "", "no survivor reported")
			return true
		}
		v := d.Sub(o.Pos)
		if v.Len() < config.Strike.OverSurvivor {
			e.Say(p, "", "", "you are over the survivor position, report survivor on board")
			return true
		}
		lat, lon := e.F.Geo(d)
		e.Say(p, "", "", "survivor bears %s, %s, %s, %s", e.Mag(v.Hdg()), phrase.Miles(v.Len()), degMin(lat, "north", "south"), degMin(lon, "east", "west"))
	case "rescued":
		e.clearDown(o.Pos)
		v := e.F.Center().Sub(o.Pos)
		e.Say(p, "", "", "outstanding, %s bears %s, %s", e.F.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	default:
		return false
	}
	return true
}

// parrot says what the radar receives from your transponder, if it can be read.
func (e *Ranges) parrot() string {
	if o := e.Tr.Own; o != nil {
		if m, _ := model.ModesOf(o.Type); m == "" {
			return "negative transponder, identified by position"
		}
	}
	switch {
	case !e.Regimes.XPOn():
		return "unable to check your transponder, confirm squawking"
	case e.Transponder.XPCode < 0:
		return "parrot sour, check transponder on"
	}
	s := fmt.Sprintf("parrot sweet, mode 3 %04d", e.Transponder.XPCode)
	if o := e.Tr.Own; o != nil { // India: mode 4
		if m, read := model.ModesOf(o.Type); read && strings.Contains(m, "4") {
			s += map[bool]string{true: ", india sweet", false: ", india sour, check mode 4"}[e.Transponder.XPM4]
		}
	}
	return s
}

func (e *Ranges) MarkDown(at geo.Vec) {
	lat, lon := e.F.Geo(at)
	e.Down = append(e.Down, desk.Down{Map: e.F.Map, Lat: lat, Lon: lon})
}

func (e *Ranges) nearestDown(from geo.Vec) (geo.Vec, bool) {
	b, ok := geo.Vec{}, false
	for _, x := range e.All() {
		for _, d := range x.Down {
			if at := e.F.Local(d.Lat, d.Lon); d.Map == e.F.Map && (!ok || at.Sub(from).Len() < b.Sub(from).Len()) {
				b, ok = at, true
			}
		}
	}
	return b, ok
}

func (e *Ranges) clearDown(at geo.Vec) {
	b, ok := e.nearestDown(at)
	if !ok {
		return
	}
	for _, x := range e.All() {
		var l []desk.Down
		for _, d := range x.Down {
			if e.F.Local(d.Lat, d.Lon).Sub(b).Len() > 100 {
				l = append(l, d)
			}
		}
		x.Down = l
	}
}
