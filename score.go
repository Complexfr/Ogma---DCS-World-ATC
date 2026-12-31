package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Range scoring: bombs and rockets followed down to the ground, when DCS or the
// server lets objects be read. The distance is to the nearest vehicle or ground
// object, otherwise to the centre of the range.

const (
	scoreFar  = 500.0  // beyond this, the impact was not aimed at this target
	scoreZone = 1500.0 // maximum distance from the centre of the range
	shackM    = 5.0    // direct hit
)

type shot struct {
	name    string
	by      string // aircraft that fired it
	hdg     float64
	p0, p1  Vec
	a0, a1  float64 // metres
	ground  float64
	t0, t1  time.Time
	unknown bool
	bomb    bool
}

type impact struct {
	pos  Vec
	hdg  float64
	name string
	air  bool // vanished in the air: dispersal, self-destruction or loss
}

type salvo struct {
	l  []impact
	at time.Time
}

// firing tracks the munitions in the air, all aircraft together.
type firing struct {
	shots   map[string]*shot
	salvos  map[string]*salvo
	targets []Obs
	f       *Airfield
}

// reSpread: munitions that open in the air, with no impact point to score.
var reSpread = regexp.MustCompile(`(?i)cbu|mk-?20|rockeye|rbk|blg|belouga|bl-?755|kmgu|ldu|sab|suu|illum|flare|chaff|tank`)

func gunName(s string) string {
	s = strings.TrimPrefix(s, "weapons.bombs.")
	if i := strings.LastIndex(s, "."); i >= 0 {
		s = s[i+1:]
	}
	return strings.Trim(strings.ReplaceAll(s, "_", " "), " ")
}

// shots receives the munitions in the air, ten times a second (lock held).
func (a *App) shots(m exportMsg, now time.Time) {
	x, e := &a.fire, a.e
	if x.shots == nil || x.f == nil || x.f.main() != e.F.main() { // positions are in the airfield's frame
		x.shots, x.salvos, x.f = map[string]*shot{}, map[string]*salvo{}, e.F
	}
	here := map[string]bool{}
	for _, r := range m.L {
		if len(r) < 6 {
			continue
		}
		id, _ := r[0].(string)
		name, _ := r[1].(string)
		var v [4]float64
		for i := range v {
			v[i], _ = r[i+2].(float64)
		}
		pos := x.f.Local(v[0], v[1])
		here[id] = true
		s := x.shots[id]
		if s == nil {
			s = &shot{name: gunName(name), bomb: reBomb.MatchString(name), p1: pos, a1: v[2], t1: now}
			s.by, s.hdg = a.shooter(x.f, pos, v[2], now)
			s.unknown = s.by == ""
			x.shots[id] = s
		}
		s.p0, s.a0, s.t0 = s.p1, s.a1, s.t1
		s.p1, s.a1, s.t1, s.ground = pos, v[2], now, v[3]
	}
	for id, s := range x.shots {
		if here[id] {
			continue
		}
		delete(x.shots, id)
		if i := s.end(); s.bomb && s.a1-s.ground < 120 && a.e.bombed(i.pos, x.f) {
			a.logLine("info", "Bombe sur une piste : elle est fermée.", "")
		}
		if s.unknown {
			continue
		}
		k := x.salvos[s.by]
		if k == nil {
			k = &salvo{}
			x.salvos[s.by] = k
		}
		k.l, k.at = append(k.l, s.end()), now
	}
}

// end extends the last known trajectory down to the ground.
func (s *shot) end() impact {
	i := impact{pos: s.p1, hdg: s.hdg, name: s.name}
	h, dt := s.a1-s.ground, s.t1.Sub(s.t0).Seconds()
	if dt > 0.01 {
		if vz := (s.a0 - s.a1) / dt; vz > 1 {
			t := math.Min(h/vz, 0.6)
			i.pos = s.p1.Add(s.p1.Sub(s.p0).Mul(math.Max(t, 0) / dt))
			h -= vz * t
		}
	}
	i.air = h > 60 || reSpread.MatchString(s.name)
	return i
}

// shooter picks the nearest aircraft at the time of release.
func (a *App) shooter(f *Airfield, pos Vec, alt float64, now time.Time) (string, float64) {
	id, hdg, best := "", 0.0, 400.0
	try := func(t *Track, name string) {
		if t == nil || now.Sub(t.Seen) > 4*time.Second || t.Ground {
			return
		}
		p := t.Pos.Add(dirVec(t.Trk).Mul(t.GS * kt * now.Sub(t.Seen).Seconds()))
		if d := math.Hypot(p.Sub(pos).Len(), t.AltFt*ft-alt); d < best {
			id, hdg, best = name, t.Trk, d
		}
	}
	try(a.e.Tr.Own, "own")
	for _, t := range a.e.Tr.List() {
		try(t, t.ID)
	}
	return id, hdg
}

// scoreTick announces finished salvos, once a second (lock held).
func (a *App) scoreTick(now time.Time) {
	x := &a.fire
	for by, k := range x.salvos {
		busy := false
		for _, s := range x.shots {
			busy = busy || s.by == by && now.Sub(s.t1) < 2*time.Second
		}
		if busy && now.Sub(k.at) < 20*time.Second || now.Sub(k.at) < 1500*time.Millisecond {
			continue
		}
		delete(x.salvos, by)
		e, who, plane := a.e, a.player, a.plane
		if by != "own" {
			if e = nil; a.sh != nil {
				for _, y := range a.sh.seats {
					if !y.host && y.eng.Tr.Own != nil && y.eng.Tr.Own.ID == by {
						e, who, plane = y.eng, y.peer.Name, y.eng.Tr.Own.Type
					}
				}
			}
		}
		if e == nil {
			continue
		}
		if who == "" {
			who = a.own().Callsign
		}
		if s, ok := e.spot(k.l, x.targets, x.f); ok {
			s.Who, s.Plane, s.At = who, planeName(plane), now
			a.book.add(s)
			if by == "own" {
				a.logLine("info", s.french(), "")
				a.note("vol", s.french(), nil)
			}
			e.callSpot(&s)
		} else {
			e.callSpot(nil)
		}
	}
}

// Score is a scored pass.
type Score struct {
	At     time.Time `json:"at"`
	Who    string    `json:"who"`
	Plane  string    `json:"plane"`
	Weapon string    `json:"weapon"`
	N      int       `json:"n"`     // impacts of the pass
	M      float64   `json:"m"`     // best impact, in metres
	Mean   float64   `json:"mean"`  // salvo average
	Clock  int       `json:"clock"` // clock position, 12 o'clock: long
	At2    string    `json:"on"`    // target
}

func (s Score) french() string {
	t := fmt.Sprintf("Impact à %d m de l'objectif (%s), à %d h, %s.", int(math.Round(s.M)), s.At2, s.Clock, s.Weapon)
	if s.N > 1 {
		t = fmt.Sprintf("%d impacts, le meilleur à %d m de l'objectif (%s), %d m en moyenne, %s.", s.N, int(math.Round(s.M)), s.At2, int(math.Round(s.Mean)), s.Weapon)
	}
	return t
}

// spot measures a salvo against the nearest target.
func (e *Engine) spot(l []impact, targets []Obs, f *Airfield) (Score, bool) {
	var hits []impact
	for _, i := range l {
		if !i.air {
			hits = append(hits, i)
		}
	}
	if len(hits) == 0 {
		return Score{}, false
	}
	c := Vec{}
	for _, i := range hits {
		c = c.Add(i.pos)
	}
	c = c.Mul(1 / float64(len(hits)))
	at, name, best := Vec{}, "", scoreFar
	try := func(p Vec, n string) {
		if d := p.Sub(c).Len(); d < best {
			at, name, best = p, n, d
		}
	}
	for _, t := range targets {
		try(f.Local(t.Lat, t.Lon), planeName(t.Type))
	}
	if name == "" {
		for _, z := range e.NoFly {
			if p := f.Local(z.Lat, z.Lon); z.Range && z.Map == f.Map && p.Sub(c).Len() < scoreZone {
				at, name = p, "centre du champ "+z.Name
			}
		}
	}
	if name == "" {
		return Score{}, false
	}
	s := Score{Weapon: hits[0].name, N: len(hits), M: math.Inf(1), At2: name}
	for _, i := range hits {
		v := i.pos.Sub(at)
		s.Mean += v.Len() / float64(len(hits))
		if v.Len() < s.M {
			s.M = v.Len()
			if s.Clock = int(math.Round(norm360(v.Hdg()-i.hdg)/30)) % 12; s.Clock == 0 {
				s.Clock = 12
			}
		}
	}
	s.M, s.Mean = math.Round(s.M*10)/10, math.Round(s.Mean*10)/10
	return s, true
}

// callSpot gives the result on the radio, only to those working the range.
func (e *Engine) callSpot(s *Score) {
	p := e.Side[svcRange]
	if p == nil || !p.ranged {
		return
	}
	switch {
	case s == nil:
		e.say(p, "", "", "no spot, unable to score")
	case s.N > 1:
		e.say(p, "", "", "%d impacts, best %d meters, %d o'clock, average %d meters", s.N, int(math.Round(s.M)), s.Clock, int(math.Round(s.Mean)))
	case s.M <= shackM:
		e.say(p, "", "", "shack, %d meters", int(math.Round(s.M)))
	default:
		e.say(p, "", "", "%d meters, %d o'clock", int(math.Round(s.M)), s.Clock)
	}
	p.spotAt = e.Now()
}

// Book keeps the passes on this PC.
type Book struct {
	path string
	l    []Score
}

const maxScores = 2000

func loadBook(dir string) *Book {
	b := &Book{path: dataPath(dir, "range.json")}
	if d, err := os.ReadFile(b.path); err == nil {
		if json.Unmarshal(d, &b.l) != nil {
			b.l = nil
		}
	}
	return b
}

func (b *Book) save() {
	d, _ := json.Marshal(b.l)
	if err := replaceFile(b.path, d); err != nil {
		log.Print("scores: ", err)
	}
}

func (b *Book) add(s Score) {
	b.l = append(b.l, s)
	if len(b.l) > maxScores {
		b.l = b.l[len(b.l)-maxScores:]
	}
	b.save()
}

// Rank is a pilot's line: their last ten passes set the ranking.
type Rank struct {
	Who    string  `json:"who"`
	Passes int     `json:"passes"`
	Mean   float64 `json:"mean"`
	Best   float64 `json:"best"`
}

func (b *Book) ranks() []Rank {
	l, last := []Rank{}, map[string][]float64{}
	at := map[string]int{}
	for _, s := range b.l {
		k := pilotKey(s.Who)
		i, ok := at[k]
		if !ok {
			i = len(l)
			at[k] = i
			l = append(l, Rank{Who: s.Who, Best: s.M})
		}
		l[i].Passes++
		l[i].Best = math.Min(l[i].Best, s.M)
		if last[k] = append(last[k], s.M); len(last[k]) > 10 {
			last[k] = last[k][1:]
		}
	}
	for i := range l {
		v := last[pilotKey(l[i].Who)]
		for _, m := range v {
			l[i].Mean += m / float64(len(v))
		}
		l[i].Mean = math.Round(l[i].Mean*10) / 10
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].Mean < l[j].Mean })
	return l
}

func (b *Book) view() any {
	n := len(b.l)
	last := []Score{}
	for i := n - 1; i >= 0 && len(last) < 30; i-- {
		last = append(last, b.l[i])
	}
	return map[string]any{"ranks": b.ranks(), "last": last}
}

// sayScore answers "say my score".
func (e *Engine) sayScore(p *Pilot) {
	if e.Book != nil {
		l := e.Book.ranks()
		for i, r := range l {
			if strings.EqualFold(r.Who, e.Tr.OwnPilot) || strings.Contains("|"+strings.ToLower(p.accepted())+"|", "|"+pilotKey(r.Who)+"|") || len(l) == 1 {
				e.say(p, "", "", "%d scored passes, average %d meters, best %d meters, rank %d of %d", r.Passes, int(math.Round(r.Mean)), int(math.Round(r.Best)), i+1, len(l))
				return
			}
		}
	}
	e.say(p, "", "", "no score recorded")
}
