package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"

	"ogma/internal/domain/geo"
)

// draft writes the line of a new airfield from what DCS measured. What it cannot know is left
// out: reporting points, alias, ILS and beacons (audit -write copies them).
func (d *data) draft(name string, m *measured, towers []tower) geo.Row {
	r := geo.Row{Map: name, Name: m.name, ElevFt: math.Round(m.altM / geo.Ft), Side: -1, Parking: m.parking}
	r.MagVar, r.GridVar = d.variation(name, m.lat, m.lon, "")
	high, above := 1500.0, 1000 // as for the other airfields
	if geo.LandOf(name).Old {
		high, above = 1000, 1500
	}
	r.Circuit = int(math.Ceil((r.ElevFt+high)/100)) * 100
	r.Max = r.Circuit + above
	l := slices.Clone(m.runways)
	slices.SortStableFunc(l, func(a, b stretch) int { return cmp.Compare(b.length(), a.length()) })
	for i, x := range l {
		a, b := x.numbers(r.MagVar)
		if a > b {
			x.a, x.b, a, b = x.b, x.a, b, a
		}
		l[i] = stretch{fmt.Sprintf("%02d/%02d", a, b), x.a, x.b}
	}
	for i, x := range l {
		side, other := sideOf(l, i)
		na, nb := x.name[:2]+side, x.name[3:]+other
		if i == 0 {
			r.A, r.B, r.Runways = x.a, x.b, []string{na, nb}
		} else {
			r.Strips = append(r.Strips, []any{x.a[0], x.a[1], x.b[0], x.b[1], na, nb})
		}
	}
	for _, t := range towers {
		if group(t.id) == "airfield"+m.id {
			r.Vhf, r.Uhf, r.Fm = written(t.mhz["vhf"]), written(t.mhz["uhf"]), written(t.mhz["fm"])
		}
	}
	return r
}

func written(mhz float64) string {
	if mhz == 0 {
		return ""
	}
	return strconv.FormatFloat(mhz, 'f', -1, 64)
}

// sideOf gives L, C or R to parallel runways, for each direction.
func sideOf(l []stretch, i int) (a, b string) {
	o := geo.Airfield{Lat: l[i].a[0], Lon: l[i].a[1]}
	o.Course = l[i].vector().Hdg()
	left, right := 0, 0
	for k, x := range l {
		if k == i || x.name != l[i].name {
			continue
		}
		if o.Local(x.a[0], x.a[1]).Dot(geo.DirVec(o.Course+90)) < 0 {
			left++
		} else {
			right++
		}
	}
	switch {
	case left+right == 0:
		return "", ""
	case left == 0:
		return "L", "R"
	case right == 0:
		return "R", "L"
	}
	return "C", "C"
}

// variation estimates the two declinations from the three nearest airfields of the map, other
// than without: they change slowly.
func (d *data) variation(name string, lat, lon float64, without string) (mag, grid float64) {
	type near struct{ m, v, g float64 }
	var l []near
	for i, r := range d.rows {
		if r.Map == name && r.Name != without {
			l = append(l, near{d.fields[i].Local(lat, lon).Len() + 1, r.MagVar, r.GridVar})
		}
	}
	slices.SortFunc(l, func(a, b near) int { return cmp.Compare(a.m, b.m) })
	sum := 0.0
	for _, x := range l[:min(3, len(l))] {
		mag, grid, sum = mag+x.v/x.m, grid+x.g/x.m, sum+1/x.m
	}
	if sum == 0 {
		return 0, 0
	}
	return math.Round(mag/sum*10) / 10, math.Round(grid/sum*10) / 10
}
