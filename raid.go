package main

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Raid à plusieurs : un objectif, une heure sur objectif, un créneau et une
// tranche d'altitude par patrouille. Commun à tous les joueurs en Partagé.

type Raid struct {
	Map      string
	Name     string
	Lat, Lon float64
	TOT      time.Time
	slots    []*raidSlot
	over     bool
}

type raidSlot struct {
	e      *Engine
	role   string
	tot    time.Time
	block  int // milliers de pieds, base de la tranche
	pushed bool
	done   bool
	at     time.Time // dernier rappel
}

const raidGap = time.Minute

var raidRoles = []struct {
	name string
	off  time.Duration // écart avec l'heure sur objectif
	re   *regexp.Regexp
}{
	{"escort", -3 * time.Minute, regexp.MustCompile(`\b(escort|sweep|cap|fighter)\b`)},
	{"suppression", -2 * time.Minute, regexp.MustCompile(`\b(sead|seed|suppression|weasel|harm)\b`)},
	{"strike", 0, regexp.MustCompile(`\b(strike|striker|bomber|attack)\b`)},
}

var reMinutes = regexp.MustCompile(`\b(?:in|target|tot|time) (\d{1,2})\b|\b(\d{1,2}) (?:minutes?|mikes?|mike)\b`)

// strikePoint : l'objectif du raid, sinon celui du JTAC ou le groupe ennemi le
// plus proche.
func (e *Engine) strikePoint() (Vec, string, bool) {
	if r := e.Air.raid; r != nil && !r.over && r.Map == e.F.Map {
		return e.F.Local(r.Lat, r.Lon), "the target", true
	}
	if e.cas != nil {
		return e.cas.pos, "the target", true
	}
	if c := e.nearFoe(); c != nil {
		return c.pos, "the target", true
	}
	return Vec{}, "", false
}

// nearFoe est le groupe ennemi au sol le plus proche, à toute distance connue.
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
	return &cluster{pos: b.Pos, alt: b.AltFt, list: []*Track{b}}
}

func (e *Engine) hhmmss(t time.Time) string {
	c := e.clock(t)
	if c.Second() == 0 {
		return c.Format("1504")
	}
	return c.Format("1504") + " and " + strconv.Itoa(c.Second()) + " seconds"
}

func (e *Engine) slot() *raidSlot {
	if e.Air.raid == nil {
		return nil
	}
	for _, s := range e.Air.raid.slots {
		if s.e == e {
			return s
		}
	}
	return nil
}

// raidAsk traite les demandes de raid faites à l'AWACS.
func (e *Engine) raidAsk(p *Pilot, in, norm string) bool {
	r := e.Air.raid
	live := r != nil && !r.over && r.Map == e.F.Map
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
			e.newRaid(lat, lon, min, "")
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
		e.raidStop()
	case "raidin":
		if s := e.slot(); live && s != nil && !s.done {
			s.pushed = true
			e.say(p, "", "", "copy push, time on target %s", e.hhmmss(s.tot))
			return true
		}
		return false
	default:
		return false
	}
	return true
}

func (e *Engine) newRaid(lat, lon float64, minutes int, name string) {
	t := e.Now().Add(time.Duration(minutes) * time.Minute)
	if s := e.clock(t).Second(); s != 0 { // minute ronde à l'heure de la mission
		t = t.Add(time.Duration(60-s) * time.Second)
	}
	e.Air.raid = &Raid{Map: e.F.Map, Name: name, Lat: lat, Lon: lon, TOT: t}
}

func (e *Engine) raidJoin(p *Pilot, norm string) {
	r := e.Air.raid
	role := ""
	for _, x := range raidRoles {
		if x.re.MatchString(norm) {
			role = x.name
		}
	}
	s := e.slot()
	if s == nil {
		s = &raidSlot{e: e, role: "strike", block: 14 + 2*len(r.slots)}
		r.slots = append(r.slots, s)
	}
	if role != "" {
		s.role = role
	}
	r.plan()
	e.say(p, "", "", "%s", e.raidText(r, s))
}

// plan donne un créneau à chacun : l'escorte et la suppression avant les
// attaquants, une minute entre deux patrouilles d'un même rôle.
func (r *Raid) plan() {
	n := map[string]int{}
	for _, s := range r.slots {
		for _, x := range raidRoles {
			if x.name == s.role {
				s.tot = r.TOT.Add(x.off)
				if s.role == "strike" {
					s.tot = s.tot.Add(time.Duration(n[s.role]) * raidGap)
				}
				n[s.role]++
			}
		}
	}
}

// need est la vitesse sol nécessaire pour être à l'heure, en noeuds.
func (e *Engine) raidSpeed(r *Raid, s *raidSlot) (dist, kts, left float64) {
	dist = e.F.Local(r.Lat, r.Lon).Sub(e.Tr.Own.Pos).Len()
	left = s.tot.Sub(e.Now()).Seconds()
	return dist, dist / math.Max(left, 1) / kt, left
}

const raidCruise = 420.0 // vitesse sol de référence, noeuds

func (e *Engine) raidText(r *Raid, s *raidSlot) string {
	o := e.Tr.Own
	v := e.F.Local(r.Lat, r.Lon).Sub(o.Pos)
	t := fmt.Sprintf("raid as %s, target bears %s, %s, time on target %s, altitude block %d to %d thousand", s.role, e.mag(v.Hdg()), miles(v.Len()), e.hhmmss(s.tot), s.block, s.block+1)
	if len(r.slots) > 1 {
		t += fmt.Sprintf(", %d flights in the package", len(r.slots))
	}
	_, kts, left := e.raidSpeed(r, s)
	push := left - v.Len()/(raidCruise*kt)
	switch {
	case left <= 0:
		t += ", time already passed, proceed when able"
	case kts > 600:
		t += fmt.Sprintf(", unable to make the time, you will be %d minutes late", int(math.Ceil((v.Len()/(raidCruise*kt)-left)/60)))
	case push > 60 && !o.Ground:
		t += fmt.Sprintf(", hold, push in %d minutes", int(math.Round(push/60)))
	case push > 60:
		t += fmt.Sprintf(", be on your way in %d minutes", int(math.Round(push/60)))
	default:
		t += fmt.Sprintf(", push now, %d knots over the ground", round(kts, 10))
	}
	return t
}

func (e *Engine) raidStop() {
	r := e.Air.raid
	r.over = true
	for _, s := range r.slots {
		if p := s.e.Side[svcAwacs]; p != nil && !s.done {
			s.e.say(p, "", "", "raid cancelled, abort, abort, abort, return to base")
		}
	}
}

// raidWatch ordonne le départ, puis corrige la vitesse.
func (e *Engine) raidWatch(p *Pilot, quiet bool) bool {
	r, s, o, now := e.Air.raid, e.slot(), e.Tr.Own, e.Now()
	if r == nil || r.over || s == nil || s.done || r.Map != e.F.Map || o == nil || !quiet {
		return false
	}
	d, kts, left := e.raidSpeed(r, s)
	switch {
	case d < 3*nm && !o.Ground && left < 240:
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
	case !s.pushed && left < d/(raidCruise*kt):
		s.pushed, s.at = true, now
		v := e.F.Local(r.Lat, r.Lon).Sub(o.Pos)
		e.say(p, "", "", "push, push, push, target heading %s, %s, %d knots over the ground", e.mag(v.Hdg()), miles(v.Len()), round(kts, 10))
		return true
	case s.pushed && now.Sub(s.at) > 75*time.Second && d > 8*nm:
		eta := d / (math.Max(o.GS, 200) * kt)
		off := eta - left
		if math.Abs(off) < 20 {
			return false
		}
		s.at = now
		if off > 0 && kts > 620 {
			e.say(p, "", "", "you are %d seconds late, unable to recover, continue at best speed", round(off, 10))
		} else if off > 0 {
			e.say(p, "", "", "you are %d seconds late, increase speed %d knots over the ground", round(off, 10), round(kts, 10))
		} else if kts < 260 {
			e.say(p, "", "", "you are %d seconds early, make a turn to lose time", round(-off, 10))
		} else {
			e.say(p, "", "", "you are %d seconds early, reduce speed %d knots over the ground", round(-off, 10), round(kts, 10))
		}
		return true
	}
	return false
}

// raidCmd vient de la fenêtre : "x,y,minutes" en NM depuis le terrain, ou "stop"
// (verrou tenu).
func (a *App) raidCmd(arg string) error {
	e := a.e
	if arg == "stop" {
		if e.Air.raid != nil && !e.Air.raid.over {
			e.raidStop()
		}
		return nil
	}
	l := strings.Split(arg, ",")
	if len(l) != 3 {
		return errors.New("objectif illisible")
	}
	var v [3]float64
	for i := range v {
		x, err := strconv.ParseFloat(strings.TrimSpace(l[i]), 64)
		if err != nil || math.IsNaN(x) || math.Abs(x) > 1000 {
			return errors.New("objectif illisible")
		}
		v[i] = x
	}
	if v[2] < 3 || v[2] > 180 {
		return errors.New("l'heure sur objectif doit être entre 3 et 180 minutes")
	}
	lat, lon := e.F.Geo(Vec{v[0] * nm, v[1] * nm})
	old := e.Air.raid
	e.newRaid(lat, lon, int(v[2]), "")
	if old != nil && !old.over { // l'heure change : les patrouilles gardent leur place
		e.Air.raid.slots = old.slots
		e.Air.raid.plan()
	}
	return nil
}

// tacView donne à la carte les sites sol-air, la route sûre et le raid.
func (a *App) tacView() map[string]any {
	e := a.e
	sams := []map[string]any{}
	for _, s := range e.sams() {
		sams = append(sams, map[string]any{"name": s.Name, "x": s.Pos.X / nm, "y": s.Pos.Y / nm, "r": s.Reach / nm})
	}
	route := [][2]float64{}
	if e.routeMap == e.F.Map {
		for _, g := range e.Route {
			v := e.F.Local(g.Lat, g.Lon)
			route = append(route, [2]float64{v.X / nm, v.Y / nm})
		}
	}
	var raid any
	if r := e.Air.raid; r != nil && !r.over && r.Map == e.F.Map {
		v := e.F.Local(r.Lat, r.Lon)
		l := []string{}
		for _, s := range r.slots {
			who := "?"
			if p := s.e.Pilots["own"]; p != nil {
				who = p.Callsign
			}
			role := map[string]string{"escort": "escorte", "suppression": "suppression", "strike": "attaque"}[s.role]
			l = append(l, fmt.Sprintf("%s, %s, %s, %d à %d 000 pieds", who, role, e.clock(s.tot).Format("15:04:05"), s.block, s.block+1))
		}
		raid = map[string]any{"x": v.X / nm, "y": v.Y / nm, "tot": e.clock(r.TOT).Format("15:04"), "in": int(math.Ceil(r.TOT.Sub(e.Now()).Minutes())), "slots": l}
	}
	return map[string]any{"sams": sams, "route": route, "raid": raid}
}
