package atc

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/port"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Range scoring: bombs and rockets followed down to the ground, when DCS or the
// server lets objects be read. The distance is to the nearest vehicle or ground
// object, otherwise to the centre of the range.

const (
	scoreFar  = 500.0  // beyond this, the impact was not aimed at this target
	scoreZone = 1500.0 // maximum distance from the centre of the range
	shackM    = 5.0    // direct hit
)

type Shot struct {
	Name    string
	By      string // aircraft that fired it
	Hdg     float64
	P0, P1  geo.Vec
	A0, A1  float64 // metres
	Ground  float64
	T0, T1  time.Time
	Unknown bool
	Bomb    bool
}

type impact struct {
	Pos  geo.Vec
	hdg  float64
	name string
	air  bool // vanished in the air: dispersal, self-destruction or loss
}

type Salvo struct {
	L  []impact
	At time.Time
}

// Firing tracks the munitions in the air, all aircraft together.
type Firing struct {
	Shots   map[string]*Shot
	Salvos  map[string]*Salvo
	Targets []traffic.Obs
	F       *geo.Airfield
}

// reSpread: munitions that open in the air, with no impact point to score.
var reSpread = regexp.MustCompile(`(?i)cbu|mk-?20|rockeye|rbk|blg|belouga|bl-?755|kmgu|ldu|sab|suu|illum|flare|chaff|tank`)

func GunName(s string) string {
	s = strings.TrimPrefix(s, "weapons.bombs.")
	if i := strings.LastIndex(s, "."); i >= 0 {
		s = s[i+1:]
	}
	return strings.Trim(strings.ReplaceAll(s, "_", " "), " ")
}

// End extends the last known trajectory down to the ground.
func (s *Shot) End() impact {
	i := impact{Pos: s.P1, hdg: s.Hdg, name: s.Name}
	h, dt := s.A1-s.Ground, s.T1.Sub(s.T0).Seconds()
	if dt > 0.01 {
		if vz := (s.A0 - s.A1) / dt; vz > 1 {
			t := math.Min(h/vz, 0.6)
			i.Pos = s.P1.Add(s.P1.Sub(s.P0).Mul(math.Max(t, 0) / dt))
			h -= vz * t
		}
	}
	i.air = h > 60 || reSpread.MatchString(s.Name)
	return i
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

func (s Score) French() string {
	t := fmt.Sprintf("Impact à %d m de l'objectif (%s), à %d h, %s.", int(math.Round(s.M)), s.At2, s.Clock, s.Weapon)
	if s.N > 1 {
		t = fmt.Sprintf("%d impacts, le meilleur à %d m de l'objectif (%s), %d m en moyenne, %s.", s.N, int(math.Round(s.M)), s.At2, int(math.Round(s.Mean)), s.Weapon)
	}
	return t
}

// Spot measures a salvo against the nearest target.
func (e *Engine) Spot(l []impact, targets []traffic.Obs, f *geo.Airfield) (Score, bool) {
	var hits []impact
	for _, i := range l {
		if !i.air {
			hits = append(hits, i)
		}
	}
	if len(hits) == 0 {
		return Score{}, false
	}
	c := geo.Vec{}
	for _, i := range hits {
		c = c.Add(i.Pos)
	}
	c = c.Mul(1 / float64(len(hits)))
	at, name, best := geo.Vec{}, "", scoreFar
	try := func(p geo.Vec, n string) {
		if d := p.Sub(c).Len(); d < best {
			at, name, best = p, n, d
		}
	}
	for _, t := range targets {
		try(f.Local(t.Lat, t.Lon), traffic.PlaneName(t.Type))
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
		v := i.Pos.Sub(at)
		s.Mean += v.Len() / float64(len(hits))
		if v.Len() < s.M {
			s.M = v.Len()
			if s.Clock = int(math.Round(geo.Norm360(v.Hdg()-i.hdg)/30)) % 12; s.Clock == 0 {
				s.Clock = 12
			}
		}
	}
	s.M, s.Mean = math.Round(s.M*10)/10, math.Round(s.Mean*10)/10
	return s, true
}

// CallSpot gives the result on the radio, only to those working the range.
func (e *Engine) CallSpot(s *Score) {
	p := e.Side[station.Range]
	if p == nil || !p.Ranged {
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
	file port.Storage
	L    []Score
}

const maxScores = 2000

func LoadBook(f port.Storage) *Book {
	b := &Book{file: f}
	if d, err := f.Load(); err == nil {
		if json.Unmarshal(d, &b.L) != nil {
			b.L = nil
		}
	}
	return b
}

func (b *Book) save() {
	d, _ := json.Marshal(b.L)
	if err := b.file.Save(d); err != nil {
		log.Print("scores: ", err)
	}
}

func (b *Book) Add(s Score) {
	b.L = append(b.L, s)
	if len(b.L) > maxScores {
		b.L = b.L[len(b.L)-maxScores:]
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

func (b *Book) Ranks() []Rank {
	l, last := []Rank{}, map[string][]float64{}
	at := map[string]int{}
	for _, s := range b.L {
		k := traffic.PilotKey(s.Who)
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
		v := last[traffic.PilotKey(l[i].Who)]
		for _, m := range v {
			l[i].Mean += m / float64(len(v))
		}
		l[i].Mean = math.Round(l[i].Mean*10) / 10
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].Mean < l[j].Mean })
	return l
}

func (b *Book) View() any {
	n := len(b.L)
	last := []Score{}
	for i := n - 1; i >= 0 && len(last) < 30; i-- {
		last = append(last, b.L[i])
	}
	return map[string]any{"ranks": b.Ranks(), "last": last}
}

// sayScore answers "say my score".
func (e *Engine) sayScore(p *Pilot) {
	if e.Book != nil {
		l := e.Book.Ranks()
		for i, r := range l {
			if strings.EqualFold(r.Who, e.Tr.OwnPilot) || strings.Contains("|"+strings.ToLower(p.Accepted())+"|", "|"+traffic.PilotKey(r.Who)+"|") || len(l) == 1 {
				e.say(p, "", "", "%d scored passes, average %d meters, best %d meters, rank %d of %d", r.Passes, int(math.Round(r.Mean)), int(math.Round(r.Best)), i+1, len(l))
				return
			}
		}
	}
	e.say(p, "", "", "no score recorded")
}
