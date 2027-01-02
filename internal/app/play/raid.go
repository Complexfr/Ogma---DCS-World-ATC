package play

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"ogma/internal/app/core"
	"ogma/internal/domain/geo"
)

// Raid prepares a common time over target.
type Raid struct {
	*core.Base
}

// RaidCmd comes from the window: "x,y,minutes" in NM from the airfield, or "stop"
// (lock held).
func (a *Raid) RaidCmd(arg string) error {
	e := a.E
	if arg == "stop" {
		if e.Air.Raid != nil && !e.Air.Raid.Over {
			e.Raids.RaidStop()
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
	lat, lon := e.F.Geo(geo.Vec{X: v[0] * geo.Nm, Y: v[1] * geo.Nm})
	old := e.Air.Raid
	e.Raids.NewRaid(lat, lon, int(v[2]), "")
	if old != nil && !old.Over { // the time changes: flights keep their place
		e.Air.Raid.Slots = old.Slots
		e.Air.Raid.Plan()
	}
	return nil
}

// Tactical is what the map shows of the war.
type Tactical struct {
	Sams  []SamSite    `json:"sams"`
	Route [][2]float64 `json:"route"`
	Raid  *RaidMark    `json:"raid"`
}

// SamSite is a site and its reach, in NM.
type SamSite struct {
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	R    float64 `json:"r"`
}

// RaidMark is the target of the raid, its time and the flights.
type RaidMark struct {
	X     float64  `json:"x"`
	Y     float64  `json:"y"`
	TOT   string   `json:"tot"`
	In    int      `json:"in"` // minutes left
	Slots []string `json:"slots"`
}

// TacView gives the map the SAM sites, the safe route and the raid.
func (a *Raid) TacView() Tactical {
	e := a.E
	sams := []SamSite{}
	for _, s := range e.Raids.Sams() {
		sams = append(sams, SamSite{s.Name, s.Pos.X / geo.Nm, s.Pos.Y / geo.Nm, s.Reach / geo.Nm})
	}
	route := [][2]float64{}
	if e.Raids.RouteMap == e.F.Map {
		for _, g := range e.Raids.Route {
			v := e.F.Local(g.Lat, g.Lon)
			route = append(route, [2]float64{v.X / geo.Nm, v.Y / geo.Nm})
		}
	}
	var raid *RaidMark
	if r := e.Air.Raid; r != nil && !r.Over && r.Map == e.F.Map {
		v := e.F.Local(r.Lat, r.Lon)
		l := []string{}
		for _, s := range r.Slots {
			who := "?"
			if p := s.E.Pilots["own"]; p != nil {
				who = p.Callsign
			}
			role := map[string]string{"escort": "escorte", "suppression": "suppression", "strike": "attaque"}[s.Role]
			l = append(l, fmt.Sprintf("%s, %s, %s, %d à %d 000 pieds", who, role, e.Clock(s.Tot).Format("15:04:05"), s.Block, s.Block+1))
		}
		raid = &RaidMark{v.X / geo.Nm, v.Y / geo.Nm, e.Clock(r.TOT).Format("15:04"), int(math.Ceil(r.TOT.Sub(e.Now()).Minutes())), l}
	}
	return Tactical{sams, route, raid}
}
