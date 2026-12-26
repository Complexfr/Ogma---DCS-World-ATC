package main

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Opérations : contrôleur aérien avancé, champ de tir, alerte, retour et
// recherche des équipages éjectés.
const (
	svcRange = "range"
	svcJtac  = "jtac"
)

var (
	reRange = regexp.MustCompile(`\brange control\b|^range\b`)
	reJtac  = regexp.MustCompile(`\b(warrior|warriors|worrier|jtac|j tac)\b`)
)

var reEject = regexp.MustCompile(`\b(eject\w*|bail\w*)\b`)

var hotRe = `\b(in|tipping|rolling|turning)( in)? (hot|from the (north|south|east|west)\w*)\b|\b(tipping|rolling) in\b|\brequest(ing)? (cleared hot|clearance|weapons? release)\b|\bin hot\b|\binbound hot\b|\bin heart\b`

var jtacOrders = []order{
	od("leave", `\b(checking out|check out|off station|good ?day|bingo|leaving|rtb)\b`, "checking out;off station"),
	od("hot", hotRe, "in hot;rolling in;tipping in"),
	od("off", `\b(off|off (safe|dry|hot|target)|weapons? (away|released?)|rifle|pickle|bombs? away|splash|ripple|bda|battle damage)\b`, "off safe;weapon away;request BDA"),
	od("nine", `\b((9|nine)[- ]?line|line ?(9|nine)|ready to copy|ready (for|to) (the )?(target|brief|tasking|copy)|request (a )?(target|tasking)|next target|new target|go ahead|send it)\b`, "ready for nine line;request target;next target"),
	od("where", `\b(talk ?on|where|bearing|direction|vector|heading|steer|update|say target)\b`, "vector to target;request talk on"),
	od("sayagain", `\bsay again\b|\brepeat\b`, "say again"),
	od("radiocheck", `\bradio check\b|\bhow do you (read|hear)\b`, "radio check"),
	od("tally", `\b(tally|capture\w*|contact|visual|in sight)\b`, "tally target"),
	od("nojoy", `\b(no joy|negative (contact|tally)|looking|cant see)\b`, "no joy;looking"),
	od("checkin", `\b(check(ing)? in|on station|available|as fragged|with you|hello|good (morning|evening|afternoon))\b`, "checking in;on station"),
	od("ack", `\b(roger|copy|copied|wilco|thanks|thank you|elevation|cleared hot|continue|wings? level)\b`, "roger;copy;wilco"),
}

var rangeOrders = []order{
	od("leave", `\b(complete|completed|leaving|checking out|check out|off range|good ?day|rtb|finished)\b`, "range work complete;leaving the range"),
	od("hot", hotRe, "in hot;rolling in;tipping in"),
	od("off", `\b(off|off (safe|dry|hot|target))\b`, "off safe;off dry"),
	od("where", `\b(where|bearing|direction|vector|heading|steer)\b`, "vector to the range"),
	od("score", `\b(score|scores|ranking|rank|spot|my (result|average))\b`, "say my score;request score"),
	od("sayagain", `\bsay again\b|\brepeat\b`, "say again"),
	od("radiocheck", `\bradio check\b|\bhow do you (read|hear)\b`, "radio check"),
	od("enter", `\b(request|check(ing)? in|inbound|enter\w*|entry|for range|range work|on station|hello)\b`, "request range entry;checking in"),
	od("ack", `\b(roger|copy|copied|wilco|thanks|thank you)\b`, "roger;copy;wilco"),
}

// ---- Contrôleur aérien avancé -------------------------------------------------

// Cas est l'attaque en cours avec le contrôleur avancé.
type Cas struct {
	ids  []string // véhicules visés
	pos  Vec
	desc string
	n    int
	hot  bool
}

type cluster struct {
	pos  Vec
	alt  float64
	list []*Track
}

// ground renvoie les véhicules au sol d'un camp, ennemi ou ami.
func (e *Engine) ground(foe bool) []*Track {
	var l []*Track
	for _, t := range e.Tr.Ships {
		if t.Land && e.sideOf(t) == map[bool]string{true: "hostile", false: "friendly"}[foe] {
			l = append(l, t)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].ID < l[j].ID })
	return l
}

// target choisit le groupe ennemi le plus proche, à moins de 40 milles.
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
	if near.Pos.Sub(o.Pos).Len() > 40*nm {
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

// describe résume un groupe : « 3 tanks and 2 trucks ».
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

// degMin dicte une coordonnée en degrés et minutes décimales.
func degMin(v float64, pos, neg string) string {
	w := pos
	if v < 0 {
		v, w = -v, neg
	}
	m := math.Round(v*60*1000) / 1000
	d := math.Floor(m / 60)
	return fmt.Sprintf("%s %d degrees %06.3f", w, int(d), m-d*60)
}

// friends : véhicules amis les plus proches de l'objectif.
func (e *Engine) friends(at Vec) (string, float64) {
	bd := math.Inf(1)
	var b *Track
	for _, t := range e.ground(false) {
		if d := t.Pos.Sub(at).Len(); d < bd {
			b, bd = t, d
		}
	}
	if b == nil || bd > 10*nm {
		return "no friendlies near", math.Inf(1)
	}
	return fmt.Sprintf("friendlies %s %d meters", cardinal(b.Pos.Sub(at).Hdg()), round(bd, 100)), bd
}

func (e *Engine) alive() int {
	n := 0
	for _, id := range e.cas.ids {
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
		e.cas = nil
		p.contacted = false
		e.say(p, "", "", "roger, thanks for the support, good day")
		return
	case "ack":
		return
	}
	if !e.Tr.SeesOthers {
		e.say(p, "", "", "no eyes on target, unable to control") // le serveur cache les unités
		return
	}
	if e.cas == nil || in == "nine" {
		c := e.target()
		if c == nil {
			e.cas = nil
			e.say(p, "", "", "no target within 40 miles, remain on station")
			return
		}
		v := c.pos.Sub(o.Pos)
		if in != "nine" {
			e.say(p, "", "", "type 2 control, bomb on coordinates, target area bears %s, %s, say when ready for 9 line", e.mag(v.Hdg()), miles(v.Len()))
			return
		}
		e.cas = &Cas{pos: c.pos, desc: c.describe(), n: len(c.list)}
		for _, t := range c.list {
			e.cas.ids = append(e.cas.ids, t.ID)
		}
		lat, lon := e.F.Geo(c.pos)
		fr, _ := e.friends(c.pos)
		out := cardinal(norm360(v.Hdg() + 90))
		e.say(p, "", "", "lines 1 to 3 from the overhead, elevation %d feet, %s, %s, %s, no mark, %s, egress %s, read back elevation and coordinates, report in",
			round(c.alt, 10), e.cas.desc, degMin(lat, "north", "south"), degMin(lon, "east", "west"), fr, out)
		return
	}
	v := e.cas.pos.Sub(o.Pos)
	switch in {
	case "hot":
		fr, d := e.friends(e.cas.pos)
		switch {
		case d < 500:
			e.say(p, "", "", "abort, abort, abort, %s, danger close", fr)
		case v.Len() > 15*nm:
			e.say(p, "", "", "continue, target %s, call in when closer", miles(v.Len()))
		case v.Len() > 1.5*nm && math.Abs(angDiff(v.Hdg(), o.Trk)) > 40:
			e.say(p, "", "", "abort, abort, abort, you are not pointing at the target, target bears %s, %s", e.mag(v.Hdg()), miles(v.Len()))
		default:
			e.cas.hot = true
			e.say(p, "", "", "cleared hot")
		}
	case "off":
		n := e.alive()
		dead := e.cas.n - n
		switch {
		case !e.cas.hot:
			e.say(p, "", "", "roger, no clearance was given, report in")
		case n == 0:
			e.say(p, "", "", "good effect on target, target destroyed, mission successful, say when ready for next target")
			e.cas = nil
		case dead > 0:
			e.say(p, "", "", "good effect, %d destroyed, %d remaining, cleared for immediate reattack, report in", dead, n)
			e.cas.hot = false
		default:
			e.say(p, "", "", "no effect observed yet, reattack approved, report in")
			e.cas.hot = false
		}
	case "tally":
		e.say(p, "", "", "that is your target, %s, report in", e.cas.desc)
	default: // où, rien en vue, reprise de contact
		e.say(p, "", "", "from your position target bears %s, %s, %s, elevation as passed, report tally", e.mag(v.Hdg()), miles(v.Len()), e.cas.desc)
	}
}

// ---- Champ de tir -------------------------------------------------------------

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

// intruders compte les autres avions dans le champ de tir, hors patrouille.
func (e *Engine) intruders(z *NoFly) int {
	n, w := 0, map[string]bool{}
	if p := e.Pilots["own"]; p != nil {
		w = e.wingmen(p)
	}
	for _, t := range e.Tr.List() {
		if !t.Ground && !w[t.ID] && e.inZone(*z, t.Pos, t.AltFt) {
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
		p.ranged = false
		e.say(p, "", "", "switches safe, leave the range heading %s, good day", e.mag(norm360(v.Hdg()+180)))
	case "where":
		e.say(p, "", "", "range %s bears %s, %s", z.Name, e.mag(v.Hdg()), miles(v.Len()))
	case "hot":
		switch n := e.intruders(z); {
		case !p.ranged:
			e.say(p, "", "", "negative, continue dry, you are not cleared into the range")
		case n > 0:
			e.say(p, "", "", "abort, abort, abort, %d aircraft in the range", n)
		case v.Len() > (z.Radius+5)*nm:
			e.say(p, "", "", "continue, call in inside %d miles", int(z.Radius)+5)
		default:
			e.say(p, "", "", "cleared hot")
		}
	case "score":
		e.sayScore(p)
	case "off":
		if e.Now().Sub(p.spotAt) < 8*time.Second {
			return // impact déjà annoncé
		}
		e.say(p, "", "", "roger, next pass at your discretion, call in, or report complete")
	default:
		if n := e.intruders(z); n > 0 {
			e.say(p, "", "", "range %s occupied by %d aircraft, hold outside, 5 miles clear, report holding", z.Name, n)
			return
		}
		p.ranged = true
		top := ""
		if z.Top > 0 {
			top = fmt.Sprintf(", %d feet or below", z.Top)
		}
		e.say(p, "", "", "range %s is yours, bears %s, %s%s, master arm safe until inbound, call in on every pass", z.Name, e.mag(v.Hdg()), miles(v.Len()), top)
	}
}

// rangeWatch prévient si quelqu'un entre pendant ton passage.
func (e *Engine) rangeWatch(p *Pilot, quiet bool) {
	if z := e.rangeZone(); p.ranged && z != nil && quiet {
		if n := e.intruders(z); n > 0 && e.once(p, "intruder", time.Minute) {
			e.say(p, "", "", "cease fire, cease fire, %d aircraft entering the range, stay dry", n)
		}
	}
}

// ---- Alerte, retour et vérification du transpondeur ------------------------------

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
	p.told["group"+g.lead.ID] = e.Now()
	go1 := ""
	if o.Ground {
		go1 = ", contact Tower for immediate departure"
	}
	e.say(p, "", "", "scramble, scramble, scramble, vector %s, climb %s, target %s%s", e.mag(v.Hdg()), thousands(math.Max(20000, g.lead.AltFt)), "group "+e.braa(g), go1)
}

// alertWatch déclenche le décollage quand une menace approche d'un avion d'alerte.
func (e *Engine) alertWatch(p *Pilot, quiet bool) {
	if !p.alert || !quiet || !e.Tr.SeesOthers {
		return
	}
	for _, g := range e.foes(100 * nm) {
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
		if l := e.foes(100 * nm); len(l) > 0 && e.Tr.SeesOthers {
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
		s := fmt.Sprintf("return approved, safe corridor direct %s, heading %s, %s, 15 thousand or below, 350 knots maximum, master arm safe, %s", name, e.mag(v.Hdg()), miles(v.Len()), e.parrot())
		for _, g := range e.foes(30 * nm) {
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
		e.say(p, "", "", "copy, survivor position marked, %s %s of %s, remain overhead if able", miles(v.Len()), cardinal(v.Hdg()), e.F.Name)
	case "survivor":
		d, ok := e.nearestDown(o.Pos)
		if !ok {
			e.say(p, "", "", "no survivor reported")
			return true
		}
		v := d.Sub(o.Pos)
		if v.Len() < 1*nm {
			e.say(p, "", "", "you are over the survivor position, report survivor on board")
			return true
		}
		lat, lon := e.F.Geo(d)
		e.say(p, "", "", "survivor bears %s, %s, %s, %s", e.mag(v.Hdg()), miles(v.Len()), degMin(lat, "north", "south"), degMin(lon, "east", "west"))
	case "rescued":
		e.clearDown(o.Pos)
		v := e.F.Center().Sub(o.Pos)
		e.say(p, "", "", "outstanding, %s bears %s, %s", e.F.Name, e.mag(v.Hdg()), miles(v.Len()))
	default:
		return false
	}
	return true
}

// parrot dit ce que le radar reçoit de ton transpondeur, s'il est lisible.
func (e *Engine) parrot() string {
	if o := e.Tr.Own; o != nil {
		if m, _ := modesOf(o.Type); m == "" {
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
	if o := e.Tr.Own; o != nil { // India : mode 4
		if m, read := modesOf(o.Type); read && strings.Contains(m, "4") {
			s += map[bool]string{true: ", india sweet", false: ", india sour, check mode 4"}[e.XPM4]
		}
	}
	return s
}

// ---- Équipages éjectés -----------------------------------------------------------

// Down est une position signalée, commune à tous les joueurs en mode Partagé.
type Down struct {
	Map      string
	Lat, Lon float64
}

func (e *Engine) all() []*Engine { return append([]*Engine{e}, e.Peers...) }

func (e *Engine) markDown(at Vec) {
	lat, lon := e.F.Geo(at)
	e.Down = append(e.Down, Down{e.F.Map, lat, lon})
}

func (e *Engine) nearestDown(from Vec) (Vec, bool) {
	b, ok := Vec{}, false
	for _, x := range e.all() {
		for _, d := range x.Down {
			if at := e.F.Local(d.Lat, d.Lon); d.Map == e.F.Map && (!ok || at.Sub(from).Len() < b.Sub(from).Len()) {
				b, ok = at, true
			}
		}
	}
	return b, ok
}

func (e *Engine) clearDown(at Vec) {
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
