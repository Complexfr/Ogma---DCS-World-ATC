package app

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
)

// onArea receives a zone from the mission, or the end of the list (lock held by
// the caller).
func (a *App) onArea(m dcs.ExportMsg) {
	if a.cfg.Source != "dcs" || m.N < 0 || m.N > 60 {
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
			a.setAreas()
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

func (a *App) staleAreas(now time.Time) {
	if len(a.areas) > 0 && now.Sub(a.areaAt) > 15*time.Second {
		a.areas, a.areaEnd = nil, false
		a.setAreas()
	}
	if l := a.e.Zones.NoFly; len(l) > 0 && l[0].Map != a.e.F.Map {
		a.setAreas() // the map was corrected afterwards
	}
}

// setAreas gives ATC the recognised zones, if the option is ticked.
func (a *App) setAreas() {
	a.e.Zones.NoFly = nil
	if !a.cfg.Areas || a.cfg.Source != "dcs" {
		return
	}
	free := strings.Fields("Alpha Bravo Charlie Delta Echo Foxtrot Golf Hotel India Juliett")
	seen := map[string]bool{}
	taken := func(s string) bool {
		return slices.ContainsFunc(a.e.Zones.NoFly, func(z model.NoFly) bool { return z.Name == s })
	}
	var unnamed []model.NoFly
	for n := 1; n <= 60; n++ {
		m, ok := a.areas[n]
		if !ok || !onGlobe(m.Lat, m.Lon) {
			continue
		}
		label, top, isRange, ok := tactical.AreaKind(m.Text)
		if !ok {
			continue
		}
		z := model.NoFly{Map: a.e.F.Map, Name: label, Lat: m.Lat, Lon: m.Lon, Radius: m.Radius / geo.Nm, Top: top, Range: isRange}
		if len(m.Pts) > 2 {
			z.Pts, z.Radius = m.Pts, 0
			// The centre of a drawn outline is its first point: use the middle.
			var c geo.Vec
			for _, p := range m.Pts {
				c = c.Add(a.e.F.Local(p[0], p[1]))
			}
			c = c.Mul(1 / float64(len(m.Pts)))
			z.Lat, z.Lon = a.e.F.Geo(c)
			for _, p := range m.Pts {
				z.Radius = math.Max(z.Radius, a.e.F.Local(p[0], p[1]).Sub(c).Len()/geo.Nm)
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
			a.e.Zones.NoFly = append(a.e.Zones.NoFly, z)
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
		a.e.Zones.NoFly = append(a.e.Zones.NoFly, z)
	}
	if s := a.areaText(); s != a.areaSaid {
		if a.areaSaid = s; s != "" {
			a.logLine("info", "Zones lues dans la mission : "+s+".", "")
		}
	}
}

func (a *App) areaText() string {
	var l []string
	for _, z := range a.e.Zones.NoFly {
		l = append(l, map[bool]string{true: "champ de tir ", false: "zone interdite "}[z.Range]+z.Name)
	}
	return strings.Join(l, ", ")
}

func (a *App) zoneView() []map[string]any {
	l := []map[string]any{}
	for _, z := range a.e.Zones.NoFly {
		if z.Map != a.e.F.Map {
			continue
		}
		p := a.e.F.Local(z.Lat, z.Lon)
		pts := [][2]float64{}
		for _, q := range z.Pts {
			v := a.e.F.Local(q[0], q[1])
			pts = append(pts, [2]float64{math.Round(v.X/geo.Nm*1000) / 1000, math.Round(v.Y/geo.Nm*1000) / 1000})
		}
		l = append(l, map[string]any{"name": z.Name, "x": p.X / geo.Nm, "y": p.Y / geo.Nm, "r": z.Radius, "top": z.Top, "range": z.Range, "pts": pts})
	}
	return l
}
