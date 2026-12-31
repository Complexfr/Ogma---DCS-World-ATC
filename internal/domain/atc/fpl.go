package atc

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"ogma/internal/domain/geo"
)

const (
	PlanCode = "OGMA-PLAN:"
)

type Plan struct {
	Ogma  string `json:"ogma,omitempty"`
	Call  string `json:"call"`  // callsign
	Pilot string `json:"pilot"` // name in DCS or SRS
	Plane string `json:"plane"`
	N     int    `json:"n"`     // number of aircraft
	Rules string `json:"rules"` // "VFR" or "IFR"
	Map   string `json:"map"`
	Dep   string `json:"dep"`
	Dest  string `json:"dest"`
	Alt   string `json:"alt"` // alternate
	Route string `json:"route"`
	Off   string `json:"off"`   // departure time, mission time
	Level int    `json:"level"` // feet
	Speed int    `json:"speed"` // knots
	EET   int    `json:"eet"`   // planned duration, minutes
	Fuel  int    `json:"fuel"`  // endurance, minutes
	Souls int    `json:"souls"`
	Task  string `json:"task"` // mission
	Notes string `json:"notes"`
}

// Filed is a plan kept by Ogma, with its life cycle.
type Filed struct {
	ID   string    `json:"id"`
	Src  string    `json:"src"`  // "ici", "fichier" or "srs"
	From string    `json:"from"` // who sent it
	Guid string    `json:"-"`
	At   time.Time `json:"at"`
	Plan Plan      `json:"plan"`

	Told   bool   `json:"told"`   // ATC acknowledged it
	Active string `json:"active"` // take-off time
	Closed string `json:"closed"` // closing time
}

var reHHMM = regexp.MustCompile(`^([01]?\d|2[0-3])[:hH]([0-5]\d)$`)

// Normal cleans up a plan and rejects incomplete ones.
func (p Plan) Normal() (Plan, error) {
	p.Ogma = ""
	p.Call, p.Pilot, p.Plane = PlainName(p.Call, 24), PlainName(p.Pilot, 40), PlainName(p.Plane, 32)
	p.Dep, p.Dest, p.Alt, p.Map = PlainName(p.Dep, 40), PlainName(p.Dest, 40), PlainName(p.Alt, 40), PlainName(p.Map, 40)
	p.Route, p.Task, p.Notes = PlainName(p.Route, 300), PlainName(p.Task, 80), PlainName(p.Notes, 400)
	if p.Rules = strings.ToUpper(p.Rules); p.Rules != "IFR" {
		p.Rules = "VFR"
	}
	between := func(v *int, lo, hi int) { *v = min(max(*v, lo), hi) }
	between(&p.N, 1, 16)
	between(&p.Level, 0, 60000)
	between(&p.Speed, 0, 1500)
	between(&p.EET, 0, 1440)
	between(&p.Fuel, 0, 1440)
	between(&p.Souls, 0, 500)
	if m := reHHMM.FindStringSubmatch(strings.TrimSpace(p.Off)); m != nil {
		p.Off = fmt.Sprintf("%02s:%s", m[1], m[2])
		if len(m[1]) == 1 {
			p.Off = "0" + m[1] + ":" + m[2]
		}
	} else {
		p.Off = ""
	}
	known := slices.ContainsFunc(geo.Fields, func(f *geo.Airfield) bool { return f.Map == p.Map })
	switch {
	case p.Call == "":
		return p, errors.New("il manque l'indicatif")
	case !known:
		return p, errors.New("il manque la carte")
	case p.Dep == "" && p.Dest == "":
		return p, errors.New("il manque le départ ou la destination")
	}
	return p, nil
}

func (p Plan) Code() string {
	b, _ := json.Marshal(p)
	return PlanCode + base64.RawURLEncoding.EncodeToString(b)
}

func (p Plan) Line() string {
	l := []string{p.Rules}
	switch {
	case p.Dep != "" && p.Dest != "":
		l = append(l, p.Dep+" vers "+p.Dest)
	case p.Dest != "":
		l = append(l, "vers "+p.Dest)
	default:
		l = append(l, "de "+p.Dep)
	}
	if p.Level > 0 {
		l = append(l, fmt.Sprintf("%d ft", p.Level))
	}
	if p.Off != "" {
		l = append(l, "départ "+strings.Replace(p.Off, ":", "h", 1))
	}
	if p.Plane != "" {
		n := p.Plane
		if p.N > 1 {
			n = fmt.Sprintf("%d %s", p.N, n)
		}
		l = append(l, n)
	}
	return strings.Join(l, " · ")
}

// hhmm is the mission time, as spoken and as written.
func (e *Engine) hhmm() (said, text string) {
	t := e.Clock(e.Now())
	return fmt.Sprintf("%02d%02d", t.Hour(), t.Minute()), fmt.Sprintf("%02d:%02d", t.Hour(), t.Minute())
}
