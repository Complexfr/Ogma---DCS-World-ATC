package cockpit

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
)

// OnArea receives a zone from the mission, or the end of the list (lock held by
// the caller).
func (a *Areas) OnArea(m dcs.ExportMsg) {
	if a.Cfg.Source != "dcs" || m.N < 0 || m.N > 60 {
		return
	}
	a.areaAt = time.Now()
	if m.End {
		changed := !a.areaEnd
		for n := range a.areas {
			if n > m.N {
				delete(a.areas, n)
				changed = true
			}
		}
		a.areaEnd = true
		if changed {
			a.SetAreas()
		}
		return
	}
	if a.areas == nil {
		a.areas = map[int]dcs.ExportMsg{}
	}
	if x, ok := a.areas[m.N]; !ok || x.Text != m.Text || x.Lat != m.Lat || x.Lon != m.Lon {
		a.areas[m.N], a.areaEnd = m, false
	}
}

func (a *Areas) StaleAreas(now time.Time) {
	if len(a.areas) > 0 && now.Sub(a.areaAt) > config.Dcs.MissionFresh {
		a.areas, a.areaEnd = nil, false
		a.SetAreas()
	}
	if l := a.E.Zones.NoFly; len(l) > 0 && l[0].Map != a.E.F.Map {
		a.SetAreas() // the map was corrected afterwards
	}
}

// SetAreas gives ATC the recognised zones, if the option is ticked.
func (a *Areas) SetAreas() {
	a.E.Zones.NoFly = nil
	if !a.Cfg.Areas || a.Cfg.Source != "dcs" {
		return
	}
	free := strings.Fields("Alpha Bravo Charlie Delta Echo Foxtrot Golf Hotel India Juliett")
	seen := map[string]bool{}
	taken := func(s string) bool {
		return slices.ContainsFunc(a.E.Zones.NoFly, func(z model.NoFly) bool { return z.Name == s })
	}
	var unnamed []model.NoFly
	for n := 1; n <= 60; n++ {
		m, ok := a.areas[n]
		if !ok || !OnGlobe(m.Lat, m.Lon) {
			continue
		}
		label, top, isRange, ok := tactical.AreaKind(m.Text)
		if !ok {
			continue
		}
		z := model.NoFly{Map: a.E.F.Map, Name: label, Lat: m.Lat, Lon: m.Lon, Radius: m.Radius / geo.Nm, Top: top, Range: isRange}
		if len(m.Pts) > 2 {
			z.Pts, z.Radius = m.Pts, 0
			// The centre of a drawn outline is its first point: use the middle.
			var c geo.Vec
			for _, p := range m.Pts {
				c = c.Add(a.E.F.Local(p[0], p[1]))
			}
			c = c.Mul(1 / float64(len(m.Pts)))
			z.Lat, z.Lon = a.E.F.Geo(c)
			for _, p := range m.Pts {
				z.Radius = math.Max(z.Radius, a.E.F.Local(p[0], p[1]).Sub(c).Len()/geo.Nm)
			}
		}
		if z.Radius < 0.1 || z.Radius > 300 {
			continue
		}
		if z.Name == "" {
			unnamed = append(unnamed, z)
			continue
		}
		key := fmt.Sprint(isRange, z.Name, math.Round(z.Lat*1000), math.Round(z.Lon*1000))
		if !seen[key] { // same zone both drawn and declared
			seen[key] = true
			a.E.Zones.NoFly = append(a.E.Zones.NoFly, z)
		}
	}
	for _, z := range unnamed { // no name of their own: the first free letter
		z.Name = free[len(free)-1]
		for _, w := range free {
			if !taken(w) {
				z.Name = w
				break
			}
		}
		a.E.Zones.NoFly = append(a.E.Zones.NoFly, z)
	}
	if s := a.AreaText(); s != a.areaSaid {
		if a.areaSaid = s; s != "" {
			a.LogLine("info", "Zones lues dans la mission : "+s+".", "")
		}
	}
}

func (a *Areas) AreaText() string {
	var l []string
	for _, z := range a.E.Zones.NoFly {
		l = append(l, map[bool]string{true: "champ de tir ", false: "zone interdite "}[z.Range]+z.Name)
	}
	return strings.Join(l, ", ")
}

// Shape is a zone on the map, in NM from the airfield.
type Shape struct {
	Name  string       `json:"name"`
	X     float64      `json:"x"`
	Y     float64      `json:"y"`
	R     float64      `json:"r"`
	Top   int          `json:"top"`
	Range bool         `json:"range"`
	Pts   [][2]float64 `json:"pts"`
	*Drawn
}

// Drawn is what only a zone of the player has.
type Drawn struct {
	Floor int    `json:"floor"`
	Kind  string `json:"kind"`
}

func (a *Areas) ZoneView() []Shape {
	l := []Shape{}
	for _, z := range a.E.Zones.NoFly {
		if z.Map != a.E.F.Map {
			continue
		}
		p := a.E.F.Local(z.Lat, z.Lon)
		pts := [][2]float64{}
		for _, q := range z.Pts {
			v := a.E.F.Local(q[0], q[1])
			pts = append(pts, [2]float64{math.Round(v.X/geo.Nm*1000) / 1000, math.Round(v.Y/geo.Nm*1000) / 1000})
		}
		l = append(l, Shape{Name: z.Name, X: p.X / geo.Nm, Y: p.Y / geo.Nm, R: z.Radius, Top: z.Top, Range: z.Range, Pts: pts})
	}
	for _, s := range geo.Sectors() {
		if s.Map == a.E.F.Map {
			l = append(l, a.sectorView(s))
		}
	}
	return l
}

// sectorView describes a zone drawn by the player, like those of the mission.
func (a *Areas) sectorView(s *geo.Sector) Shape {
	at := func(lat, lon float64) [2]float64 {
		v := a.E.F.Local(lat, lon)
		return [2]float64{math.Round(v.X/geo.Nm*1000) / 1000, math.Round(v.Y/geo.Nm*1000) / 1000}
	}
	pts := [][2]float64{}
	if len(s.Pts) > 1 {
		for _, q := range s.Pts {
			pts = append(pts, at(q[0], q[1]))
		}
	}
	c := at(s.Middle())
	name := s.Name
	if s.Zone != nil {
		name = s.Zone.Station(s.Kind)
	}
	return Shape{Name: name, X: c[0], Y: c[1], R: s.Reach() / geo.Nm, Top: s.Ceiling, Pts: pts, Drawn: &Drawn{s.Floor, s.Kind}}
}
