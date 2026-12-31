package tactical

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"time"

	"ogma/internal/domain/atc/civil"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/port"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Ranges runs the bombing range, the forward air controller and the scores.
type Ranges struct {
	*desk.Desk
	Transponder *flightdata.Transponder
	Regimes     *civil.Regimes
	Zones       *Zones

	Book *model.Book
}

// Range scoring: bombs and rockets followed down to the ground, when DCS or the
// server lets objects be read. The distance is to the nearest vehicle or ground
// object, otherwise to the centre of the range.

const (
	scoreFar  = 500.0  // beyond this, the impact was not aimed at this target
	scoreZone = 1500.0 // maximum distance from the centre of the range
	shackM    = 5.0    // direct hit
)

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

// Spot measures a salvo against the nearest target.
func (e *Ranges) Spot(l []impact, targets []traffic.Obs, f *geo.Airfield) (model.Score, bool) {
	var hits []impact
	for _, i := range l {
		if !i.air {
			hits = append(hits, i)
		}
	}
	if len(hits) == 0 {
		return model.Score{}, false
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
		for _, z := range e.Zones.NoFly {
			if p := f.Local(z.Lat, z.Lon); z.Range && z.Map == f.Map && p.Sub(c).Len() < scoreZone {
				at, name = p, "centre du champ "+z.Name
			}
		}
	}
	if name == "" {
		return model.Score{}, false
	}
	s := model.Score{Weapon: hits[0].name, N: len(hits), M: math.Inf(1), At2: name}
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
func (e *Ranges) CallSpot(s *model.Score) {
	p := e.Side[station.Range]
	if p == nil || !p.Ranged {
		return
	}
	switch {
	case s == nil:
		e.Say(p, "", "", "no spot, unable to score")
	case s.N > 1:
		e.Say(p, "", "", "%d impacts, best %d meters, %d o'clock, average %d meters", s.N, int(math.Round(s.M)), s.Clock, int(math.Round(s.Mean)))
	case s.M <= shackM:
		e.Say(p, "", "", "shack, %d meters", int(math.Round(s.M)))
	default:
		e.Say(p, "", "", "%d meters, %d o'clock", int(math.Round(s.M)), s.Clock)
	}
	p.SpotAt = e.Now()
}

func LoadBook(f port.Storage) *model.Book {
	b := &model.Book{File: f}
	if d, err := f.Load(); err == nil {
		if json.Unmarshal(d, &b.L) != nil {
			b.L = nil
		}
	}
	return b
}

// sayScore answers "say my score".
func (e *Ranges) sayScore(p *model.Pilot) {
	if e.Book != nil {
		l := e.Book.Ranks()
		for i, r := range l {
			if strings.EqualFold(r.Who, e.Tr.OwnPilot) || strings.Contains("|"+strings.ToLower(p.Accepted())+"|", "|"+traffic.PilotKey(r.Who)+"|") || len(l) == 1 {
				e.Say(p, "", "", "%d scored passes, average %d meters, best %d meters, rank %d of %d", r.Passes, int(math.Round(r.Mean)), int(math.Round(r.Best)), i+1, len(l))
				return
			}
		}
	}
	e.Say(p, "", "", "no score recorded")
}
