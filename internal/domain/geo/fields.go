package geo

import (
	"math"
	"strconv"
	"strings"

	"ogma/assets"
)

// Fields are the airfields of assets/airfields.json, in the order of the file.
var Fields = func() []*Airfield {
	rows, err := ReadRows(assets.Airfields)
	if err != nil {
		panic("assets/airfields.json: " + err.Error())
	}
	var l []*Airfield
	for _, r := range rows {
		a := &Airfield{Map: r.Map, Name: r.Name, Lat: r.A[0], Lon: r.A[1], ElevFt: r.ElevFt, MagVar: r.MagVar, GridVar: r.GridVar, RwyA: r.Runways[0], RwyB: r.Runways[1],
			ArrCalm: r.Runways[0], DepCalm: r.Runways[0], PatternSideA: r.Side, BothLeft: r.Holds == nil, CircuitFt: r.Circuit, MaxFt: r.Max,
			VecA: strings.Contains(r.Vectors, "A"), VecB: strings.Contains(r.Vectors, "B")}
		a.readTower(r)
		a.readRunway(r)
		a.readGround(r)
		a.readWays(r)
		if r.Vectors == "" { // airfields not taken from a chart: the terrain decides
			a.VecA, a.VecB = a.clearFinal(a.RwyA), a.clearFinal(a.RwyB)
			a.Flat = a.VecA && a.VecB
		}
		a.Ils, a.Nav = r.Ils, r.Nav
		if r.Transition != nil {
			a.Transition = *r.Transition
		}
		a.readStrips(r)
		l = append(l, a)
	}
	return l
}()

func (a *Airfield) readTower(r Row) {
	for _, s := range []string{r.Vhf, r.Uhf, r.Fm} {
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			a.Tower = append(a.Tower, v)
		}
	}
	if a.Tower == nil {
		a.Tower = []float64{122.8} // no ATC in DCS: common frequency
	}
}

func (a *Airfield) readRunway(r Row) {
	a.Flat = a.VecB // only the A runways of the Georgian coast have a single safe side
	end := a.Local(r.B[0], r.B[1])
	a.Course, a.Length = end.Hdg(), end.Len()
	if len(r.Calm) == 2 {
		pick := map[byte]string{'A': a.RwyA, 'B': a.RwyB}
		a.ArrCalm, a.DepCalm = pick[r.Calm[0]], pick[r.Calm[1]]
	}
	if len(r.Alias) == 2 {
		a.Alias = [2]string{r.Alias[0], r.Alias[1]}
	}
}

// readGround places the holding points and the parking.
func (a *Airfield) readGround(r Row) {
	side := float64(r.Apron)
	if side == 0 {
		side = 1
	}
	for i, rwy := range []string{a.RwyA, a.RwyB} {
		// No coordinates on the chart: at the runway edge, on the parking side.
		s := side
		if i == 1 {
			s = -s
		}
		a.holdPos[i] = a.From(rwy, -50, s*90)
		if len(r.Holds) == 2 {
			a.HoldName[i] = r.Holds[i]
			if p, ok := r.HoldPos[r.Holds[i]]; ok {
				a.holdPos[i] = a.Local(p[0], p[1])
			}
		}
	}
	a.Parking = a.From(a.RwyA, -a.Length*0.75, side*290)
	if len(r.Parking) == 2 {
		a.Parking = a.Local(r.Parking[0], r.Parking[1])
	}
	if a.Half = 40; r.Rough == 1 {
		a.Half = 70
	}
	a.Rough = r.Rough == 2
	a.placeHolds(r.Holds == nil && len(r.Parking) == 2)
}

// readWays reads the entry points and the taxiways.
func (a *Airfield) readWays(r Row) {
	for _, p := range r.Points {
		key := p[0].(string)
		w := strings.Fields(key)
		for i := range w {
			w[i] = strings.ToUpper(w[i][:1]) + w[i][1:]
		}
		a.Points = append(a.Points, Point{strings.Join(w, " "), key, a.Local(p[1].(float64), p[2].(float64)), p[3].(string)})
	}
	for _, w := range r.Ways {
		way := Way{Name: w[0].(string)}
		for _, p := range w[1:] {
			xy := p.([]any)
			way.Pts = append(way.Pts, Vec{xy[0].(float64), xy[1].(float64)})
		}
		a.Ways = append(a.Ways, way)
	}
	a.net = buildNet(a.Ways, a)
}

// readStrips adds the other runways.
func (a *Airfield) readStrips(r Row) {
	a.Strips = []*Airfield{a}
	for _, s := range r.Strips {
		a.Strips = append(a.Strips, a.strip(s))
	}
	for _, s := range a.Strips[1:] {
		s.Strips = a.Strips
	}
	for _, s := range a.Strips {
		s.useChart(a.Strips)
	}
}

// strip builds another runway of the same airfield: same name, frequencies and
// altitudes, different axis.
func (a *Airfield) strip(s []any) *Airfield {
	n := func(i int) float64 { return s[i].(float64) }
	b := *a
	b.Lat, b.Lon, b.RwyA, b.RwyB, b.Alias = n(0), n(1), s[4].(string), s[5].(string), [2]string{}
	b.ArrCalm, b.DepCalm = b.RwyA, b.RwyA
	end := b.Local(n(2), n(3))
	b.Course, b.Length = end.Hdg(), end.Len()
	b.Parking = b.Local(a.Geo(a.Parking))
	b.Points = nil
	for _, p := range a.Points {
		p.Pos = b.Local(a.Geo(p.Pos))
		b.Points = append(b.Points, p)
	}
	b.placeHolds(true)
	b.VecA, b.VecB = b.clearFinal(b.RwyA), b.clearFinal(b.RwyB)
	b.Flat = b.VecA && b.VecB
	return &b
}

// placeHolds puts the holding points at the runway edge, on the parking side.
func (a *Airfield) placeHolds(ok bool) {
	if !ok {
		return
	}
	_, c := a.Rel(a.RwyA, a.Parking)
	s := math.Copysign(90, c)
	a.holdPos = [2]Vec{a.From(a.RwyA, -50, s), a.From(a.RwyB, -50, -s)}
}
