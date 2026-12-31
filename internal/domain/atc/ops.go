package atc

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

var (
	reRange = regexp.MustCompile(`\brange control\b|^range\b`)
	reJtac  = regexp.MustCompile(`\b(warrior|warriors|worrier|jtac|j tac)\b`)
)

var reEject = regexp.MustCompile(`\b(eject\w*|bail\w*)\b`)

// ---- Forward air controller ---------------------------------------------------

// Cas is the attack in progress with the forward air controller.
type Cas struct {
	Ids  []string // targeted vehicles
	pos  geo.Vec
	desc string
	n    int
	Hot  bool
}

type cluster struct {
	pos  geo.Vec
	alt  float64
	list []*traffic.Track
}

// ground returns the ground vehicles of one side, enemy or friendly.
func (e *Engine) ground(foe bool) []*traffic.Track {
	var l []*traffic.Track
	for _, t := range e.Tr.Ships {
		if t.Land && e.sideOf(t) == map[bool]string{true: "hostile", false: "friendly"}[foe] {
			l = append(l, t)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].ID < l[j].ID })
	return l
}

// target picks the nearest enemy group, within 40 miles.
func (e *Engine) target() *cluster {
	o := e.Tr.Own
	l := e.ground(true)
	if o == nil || len(l) == 0 {
		return nil
	}
	near := l[0]
	for _, t := range l {
		if t.Pos.Sub(o.Pos).Len() < near.Pos.Sub(o.Pos).Len() {
			near = t
		}
	}
	if near.Pos.Sub(o.Pos).Len() > 40*geo.Nm {
		return nil
	}
	c := &cluster{}
	for _, t := range l {
		if t.Pos.Sub(near.Pos).Len() < 800 {
			c.list = append(c.list, t)
			c.pos, c.alt = c.pos.Add(t.Pos), c.alt+t.AltFt
		}
	}
	k := 1 / float64(len(c.list))
	c.pos, c.alt = c.pos.Mul(k), c.alt*k
	return c
}

var landKinds = []struct{ re, name string }{
	{`(?i)sa-|s-300|s-75|s-125|kub|buk|osa|tor |tor_|strela|tunguska|2s6|igla|patriot|hawk|roland|rapier|nasams`, "air defense missile"},
	{`(?i)zsu|zu-?23|shilka|vulcan|gepard|flak|s-60|aaa|bofors|ks-19`, "anti-aircraft gun"},
	{`(?i)t-?(34|55|62|72|80|90)|leopard|abrams|m-?1a|challenger|leclerc|merkava|m-?60|chieftain|ztz|tiger|pz`, "tank"},
	{`(?i)bmp|btr|bmd|brdm|mtlb|mt-lb|bradley|m-?113|marder|warrior|lav|stryker|aav|zbd|boman|cobra|hmmwv|hummer`, "armored vehicle"},
	{`(?i)2s|sau|msta|akatsia|gvozd|paladin|m-?109|grad|smerch|uragan|mlrs|dana|howitzer|m-?12|plz`, "artillery"},
	{`(?i)soldier|infantry|paratroop|insurgent|manpad|stinger`, "troops"},
	{`(?i)ural|kamaz|zil|gaz|truck|tr[_ ]|kraz|uaz|atz|atmz|m-?818|land_?rover|bus|bedford|blitz`, "truck"},
}

var landRe = func() (l []*regexp.Regexp) {
	for _, x := range landKinds {
		l = append(l, regexp.MustCompile(x.re))
	}
	return
}()

func landName(t string) string {
	for i, r := range landRe {
		if r.MatchString(t) {
			return landKinds[i].name
		}
	}
	return "vehicle"
}

// describe sums up a group: "3 tanks and 2 trucks".
func (c *cluster) describe() string {
	n, order := map[string]int{}, []string{}
	for _, t := range c.list {
		k := landName(t.Type)
		if n[k] == 0 {
			order = append(order, k)
		}
		n[k]++
	}
	sort.SliceStable(order, func(i, j int) bool { return n[order[i]] > n[order[j]] })
	var l []string
	for _, k := range order[:min(3, len(order))] {
		s := fmt.Sprintf("%d %s", n[k], k)
		if n[k] > 1 && k != "troops" && k != "artillery" {
			s += "s"
		}
		l = append(l, s)
	}
	if len(l) > 1 {
		return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
	}
	return strings.Join(l, "")
}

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

// friends: friendly vehicles closest to the target.
func (e *Engine) friends(at geo.Vec) (string, float64) {
	bd := math.Inf(1)
	var b *traffic.Track
	for _, t := range e.ground(false) {
		if d := t.Pos.Sub(at).Len(); d < bd {
			b, bd = t, d
		}
	}
	if b == nil || bd > 10*geo.Nm {
		return "no friendlies near", math.Inf(1)
	}
	return fmt.Sprintf("friendlies %s %d meters", phrase.Cardinal(b.Pos.Sub(at).Hdg()), phrase.Round(bd, 100)), bd
}

func (e *Engine) alive() int {
	n := 0
	for _, id := range e.Cas.Ids {
		if t := e.Tr.Ships[id]; t != nil && e.Now().Sub(t.Seen) < 6*time.Second {
			n++
		}
	}
	return n
}

func (e *Engine) jtac(p *Pilot, in string) {
	o := e.Tr.Own
	if o == nil {
		e.say(p, "", "", "no contact with you, say your position")
		return
	}
	switch in {
	case "leave":
		e.Cas = nil
		p.Contacted = false
		e.say(p, "", "", "roger, thanks for the support, good day")
		return
	case "ack":
		return
	}
	if !e.Tr.SeesOthers {
		e.say(p, "", "", "no eyes on target, unable to control") // the server hides the units
		return
	}
	if e.Cas == nil || in == "nine" {
		c := e.target()
		if c == nil {
			e.Cas = nil
			e.say(p, "", "", "no target within 40 miles, remain on station")
			return
		}
		v := c.pos.Sub(o.Pos)
		if in != "nine" {
			e.say(p, "", "", "type 2 control, bomb on coordinates, target area bears %s, %s, say when ready for 9 line", e.Mag(v.Hdg()), phrase.Miles(v.Len()))
			return
		}
		e.Cas = &Cas{pos: c.pos, desc: c.describe(), n: len(c.list)}
		for _, t := range c.list {
			e.Cas.Ids = append(e.Cas.Ids, t.ID)
		}
		lat, lon := e.F.Geo(c.pos)
		fr, _ := e.friends(c.pos)
		out := phrase.Cardinal(geo.Norm360(v.Hdg() + 90))
		e.say(p, "", "", "lines 1 to 3 from the overhead, elevation %d feet, %s, %s, %s, no mark, %s, egress %s, read back elevation and coordinates, report in",
			phrase.Round(c.alt, 10), e.Cas.desc, degMin(lat, "north", "south"), degMin(lon, "east", "west"), fr, out)
		return
	}
	v := e.Cas.pos.Sub(o.Pos)
	switch in {
	case "hot":
		fr, d := e.friends(e.Cas.pos)
		switch {
		case d < 500:
			e.say(p, "", "", "abort, abort, abort, %s, danger close", fr)
		case v.Len() > 15*geo.Nm:
			e.say(p, "", "", "continue, target %s, call in when closer", phrase.Miles(v.Len()))
		case v.Len() > 1.5*geo.Nm && math.Abs(geo.AngDiff(v.Hdg(), o.Trk)) > 40:
			e.say(p, "", "", "abort, abort, abort, you are not pointing at the target, target bears %s, %s", e.Mag(v.Hdg()), phrase.Miles(v.Len()))
		default:
			e.Cas.Hot = true
			e.say(p, "", "", "cleared hot")
		}
	case "off":
		n := e.alive()
		dead := e.Cas.n - n
		switch {
		case !e.Cas.Hot:
			e.say(p, "", "", "roger, no clearance was given, report in")
		case n == 0:
			e.say(p, "", "", "good effect on target, target destroyed, mission successful, say when ready for next target")
			e.Cas = nil
		case dead > 0:
			e.say(p, "", "", "good effect, %d destroyed, %d remaining, cleared for immediate reattack, report in", dead, n)
			e.Cas.Hot = false
		default:
			e.say(p, "", "", "no effect observed yet, reattack approved, report in")
			e.Cas.Hot = false
		}
	case "tally":
		e.say(p, "", "", "that is your target, %s, report in", e.Cas.desc)
	default: // where, no joy, contact regained
		e.say(p, "", "", "from your position target bears %s, %s, %s, elevation as passed, report tally", e.Mag(v.Hdg()), phrase.Miles(v.Len()), e.Cas.desc)
	}
}

// ---- Range --------------------------------------------------------------------

func (e *Engine) rangeZone() *NoFly {
	o := e.Tr.Own
	var b *NoFly
	for i := range e.NoFly {
		z := &e.NoFly[i]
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
func (e *Engine) intruders(z *NoFly) int {
	n, w := 0, map[string]bool{}
	if p := e.Pilots["own"]; p != nil {
		w = e.Wingmen(p)
	}
	for _, t := range e.Tr.List() {
		if !t.Ground && !w[t.ID] && e.InZone(*z, t.Pos, t.AltFt) {
			n++
		}
	}
	return n
}

func (e *Engine) rangeCtl(p *Pilot, in string) {
	o := e.Tr.Own
	if o == nil {
		e.say(p, "", "", "no contact with you, say your position")
		return
	}
	z := e.rangeZone()
	if in == "ack" {
		return
	}
	if z == nil {
		e.say(p, "", "", "no range is open today")
		return
	}
	c := e.F.Local(z.Lat, z.Lon)
	v := c.Sub(o.Pos)
	switch in {
	case "leave":
		p.Ranged = false
		e.say(p, "", "", "switches safe, leave the range heading %s, good day", e.Mag(geo.Norm360(v.Hdg()+180)))
	case "where":
		e.say(p, "", "", "range %s bears %s, %s", z.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	case "hot":
		switch n := e.intruders(z); {
		case !p.Ranged:
			e.say(p, "", "", "negative, continue dry, you are not cleared into the range")
		case n > 0:
			e.say(p, "", "", "abort, abort, abort, %d aircraft in the range", n)
		case v.Len() > (z.Radius+5)*geo.Nm:
			e.say(p, "", "", "continue, call in inside %d miles", int(z.Radius)+5)
		default:
			e.say(p, "", "", "cleared hot")
		}
	case "score":
		e.sayScore(p)
	case "off":
		if e.Now().Sub(p.spotAt) < 8*time.Second {
			return // impact already called
		}
		e.say(p, "", "", "roger, next pass at your discretion, call in, or report complete")
	default:
		if n := e.intruders(z); n > 0 {
			e.say(p, "", "", "range %s occupied by %d aircraft, hold outside, 5 miles clear, report holding", z.Name, n)
			return
		}
		p.Ranged = true
		top := ""
		if z.Top > 0 {
			top = fmt.Sprintf(", %d feet or below", z.Top)
		}
		e.say(p, "", "", "range %s is yours, bears %s, %s%s, master arm safe until inbound, call in on every pass", z.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()), top)
	}
}

// rangeWatch warns if someone enters during your pass.
func (e *Engine) rangeWatch(p *Pilot, quiet bool) {
	if z := e.rangeZone(); p.Ranged && z != nil && quiet {
		if n := e.intruders(z); n > 0 && e.Once(p, "intruder", time.Minute) {
			e.say(p, "", "", "cease fire, cease fire, %d aircraft entering the range, stay dry", n)
		}
	}
}

// ---- Alert, return to base and transponder check ---------------------------------

func (e *Engine) foes(within float64) (l []group) {
	for _, g := range e.groups(within) {
		if g.side == "hostile" {
			l = append(l, g)
		}
	}
	return
}

func (e *Engine) scramble(p *Pilot, g group) {
	p.alert = false
	o := e.Tr.Own
	v := g.lead.Pos.Sub(o.Pos)
	p.Told["group"+g.lead.ID] = e.Now()
	go1 := ""
	if o.Ground {
		go1 = ", contact Tower for immediate departure"
	}
	e.say(p, "", "", "scramble, scramble, scramble, vector %s, climb %s, target %s%s", e.Mag(v.Hdg()), thousands(math.Max(20000, g.lead.AltFt)), "group "+e.braa(g), go1)
}

// alertWatch orders the scramble when a threat approaches an alert aircraft.
func (e *Engine) alertWatch(p *Pilot, quiet bool) {
	if !p.alert || !quiet || !e.Tr.SeesOthers {
		return
	}
	for _, g := range e.foes(100 * geo.Nm) {
		if !strings.HasPrefix(aspect(g.lead, e.Tr.Own.Pos), "drag") {
			e.scramble(p, g)
			return
		}
	}
}

func (e *Engine) ops(p *Pilot, in, norm string) bool {
	o := e.Tr.Own
	switch in {
	case "alert":
		if l := e.foes(100 * geo.Nm); len(l) > 0 && e.Tr.SeesOthers {
			e.scramble(p, l[0])
		} else if !e.Tr.SeesOthers {
			e.say(p, "", "", "no picture available, unable to call a scramble")
		} else {
			p.alert = true
			e.say(p, "", "", "roger, alert 5, monitor this frequency, no tasking at this time")
		}
	case "rtb":
		p.alert = false
		pos, name := e.F.Center(), e.F.Name
		if c := e.carrier(); c != nil && e.CV.Phase != "" {
			pos, name = c.Pos, "mother"
		}
		v := pos.Sub(o.Pos)
		s := fmt.Sprintf("return approved, safe corridor direct %s, heading %s, %s, 15 thousand or below, 350 knots maximum, master arm safe, %s", name, e.Mag(v.Hdg()), phrase.Miles(v.Len()), e.parrot())
		for _, g := range e.foes(30 * geo.Nm) {
			if aspect(g.lead, o.Pos) == "hot" {
				s += ", caution, group trailing you, " + e.braa(g)
				break
			}
		}
		e.say(p, "", "", "%s", s)
	case "parrot":
		e.say(p, "", "", "%s", e.parrot())
	case "bda":
		e.say(p, "", "", "copy your report, passed to intelligence, say playtime remaining")
	case "playtime":
		e.say(p, "", "", "copy playtime")
	case "ejected":
		e.markDown(o.Pos)
		v := o.Pos.Sub(e.F.Center())
		e.say(p, "", "", "copy, survivor position marked, %s %s of %s, remain overhead if able", phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()), e.F.Name)
	case "survivor":
		d, ok := e.nearestDown(o.Pos)
		if !ok {
			e.say(p, "", "", "no survivor reported")
			return true
		}
		v := d.Sub(o.Pos)
		if v.Len() < 1*geo.Nm {
			e.say(p, "", "", "you are over the survivor position, report survivor on board")
			return true
		}
		lat, lon := e.F.Geo(d)
		e.say(p, "", "", "survivor bears %s, %s, %s, %s", e.Mag(v.Hdg()), phrase.Miles(v.Len()), degMin(lat, "north", "south"), degMin(lon, "east", "west"))
	case "rescued":
		e.clearDown(o.Pos)
		v := e.F.Center().Sub(o.Pos)
		e.say(p, "", "", "outstanding, %s bears %s, %s", e.F.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	default:
		return false
	}
	return true
}

// parrot says what the radar receives from your transponder, if it can be read.
func (e *Engine) parrot() string {
	if o := e.Tr.Own; o != nil {
		if m, _ := ModesOf(o.Type); m == "" {
			return "negative transponder, identified by position"
		}
	}
	switch {
	case !e.XPOn():
		return "unable to check your transponder, confirm squawking"
	case e.XPCode < 0:
		return "parrot sour, check transponder on"
	}
	s := fmt.Sprintf("parrot sweet, mode 3 %04d", e.XPCode)
	if o := e.Tr.Own; o != nil { // India: mode 4
		if m, read := ModesOf(o.Type); read && strings.Contains(m, "4") {
			s += map[bool]string{true: ", india sweet", false: ", india sour, check mode 4"}[e.XPM4]
		}
	}
	return s
}

// ---- Ejected crews ---------------------------------------------------------------

// Down is a reported position, common to all players in Shared mode.
type Down struct {
	Map      string
	Lat, Lon float64
}

func (e *Engine) all() []*Engine { return append([]*Engine{e}, e.Peers...) }

func (e *Engine) markDown(at geo.Vec) {
	lat, lon := e.F.Geo(at)
	e.Down = append(e.Down, Down{e.F.Map, lat, lon})
}

func (e *Engine) nearestDown(from geo.Vec) (geo.Vec, bool) {
	b, ok := geo.Vec{}, false
	for _, x := range e.all() {
		for _, d := range x.Down {
			if at := e.F.Local(d.Lat, d.Lon); d.Map == e.F.Map && (!ok || at.Sub(from).Len() < b.Sub(from).Len()) {
				b, ok = at, true
			}
		}
	}
	return b, ok
}

func (e *Engine) clearDown(at geo.Vec) {
	b, ok := e.nearestDown(at)
	if !ok {
		return
	}
	for _, x := range e.all() {
		var l []Down
		for _, d := range x.Down {
			if e.F.Local(d.Lat, d.Lon).Sub(b).Len() > 100 {
				l = append(l, d)
			}
		}
		x.Down = l
	}
}
