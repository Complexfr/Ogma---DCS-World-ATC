package geo

import (
	"math"
	"regexp"
	"slices"
	"sort"

	"ogma/internal/config"
)

// Stop is a holding point marked by a sign in DCS.
type Stop struct {
	Name string
	Pos  Vec
}

// inBand tells whether a point is on the runway, extensions included.
func (a *Airfield) inBand(p Vec) bool {
	d, c := a.Rel(a.RwyA, p)
	return math.Abs(c) < config.Taxi.AxisBand && d < 90 && -d < a.Length+90
}

// useChart sets up the airfield's taxi chart in this runway's frame.
func (a *Airfield) useChart(strips []*Airfield) {
	c := charts[a.Map+"|"+a.Name]
	if c == nil {
		return
	}
	if !c.osm {
		a.Half = 30 // the thresholds come from DCS
	}
	b := &Airfield{Lat: c.Origin[0], Lon: c.Origin[1]}
	at := func(x, y float64) Vec { return a.Local(b.Geo(Vec{x, y})) }
	a.net = a.chartNet(c, strips, at)
	a.stops = nil
	for _, h := range c.Holds {
		if p := at(h[1].(float64), h[2].(float64)); a.owns(p, strips) {
			a.stops = append(a.stops, Stop{h[0].(string), p})
		}
	}
	a.defaultHolds()
}

// chartNet reads the taxiways of a chart; at gives a position in this runway's frame.
func (a *Airfield) chartNet(c *Chart, strips []*Airfield, at func(x, y float64) Vec) *taxiNet {
	n := &taxiNet{chart: true, side: func(p Vec) float64 { _, c := a.Rel(a.RwyA, p); return c }}
	for i := 0; i+1 < len(c.Nodes); i += 2 {
		p := at(c.Nodes[i], c.Nodes[i+1])
		n.pos, n.adj = append(n.pos, p), append(n.adj, nil)
		n.entry = append(n.entry, a.inBand(p))
		n.other = append(n.other, slices.ContainsFunc(strips, func(s *Airfield) bool { return s != a && s.inBand(s.Local(a.Geo(p))) }))
	}
	for i := 0; i+2 < len(c.Edges); i += 3 {
		f, t, s := c.Edges[i], c.Edges[i+1], c.Names[c.Edges[i+2]]
		l := n.pos[f].Sub(n.pos[t]).Len()
		n.adj[f] = append(n.adj[f], edge{t, l, s})
		n.adj[t] = append(n.adj[t], edge{f, l, s})
	}
	return n
}

// owns tells whether the sign of a holding point is for this runway: the nearest one.
func (a *Airfield) owns(p Vec, strips []*Airfield) bool {
	mine, best := false, 250.0
	for _, s := range strips {
		d, x := s.Rel(s.RwyA, s.Local(a.Geo(p)))
		if x = math.Abs(x); x < best && d < 150 && -d < s.Length+150 {
			mine, best = s == a, x
		}
	}
	return mine && best > config.Taxi.AxisBand
}

// defaultHolds gives each threshold its nearest holding point, on the parking side.
func (a *Airfield) defaultHolds() {
	_, side := a.Rel(a.RwyA, a.Parking)
	for i, rwy := range []string{a.RwyA, a.RwyB} {
		best := 700.0
		for _, s := range a.stops {
			d, x := a.Rel(rwy, s.Pos)
			_, xa := a.Rel(a.RwyA, s.Pos)
			w := math.Abs(d) + map[bool]float64{true: 0, false: 250}[xa*side > 0] + map[bool]float64{true: 0, false: 60}[s.Name != ""]
			if w < best && math.Abs(x) < 250 {
				best, a.holdPos[i], a.HoldName[i] = w, s.Pos, s.Name
			}
		}
	}
}

// chartHold puts the holding point of a route on the DCS sign.
func (a *Airfield) chartHold(r *TaxiRoute) (Stop, bool) {
	for i := len(r.Path) - 1; i > 0; i-- {
		best, bd, bt := -1, 35.0, 0.0
		for k, s := range a.stops {
			if t, d := Project(r.Path[i-1], r.Path[i], s.Pos); d < bd {
				best, bd, bt = k, d, t
			}
		}
		if best >= 0 {
			p := r.Path[i-1].Add(r.Path[i].Sub(r.Path[i-1]).Mul(bt))
			r.Path, r.Legs = append(append([]Vec{}, r.Path[:i]...), p), r.Legs[:i]
			r.Pos = p
			return a.stops[best], true
		}
	}
	return Stop{}, false
}

// signHold finds the holding point of the threshold, on the same side as the aircraft.
func (a *Airfield) signHold(from Vec, rwy string) *TaxiRoute {
	_, side := a.Rel(rwy, from)
	best, bd := -1, 400.0
	for i, s := range a.stops {
		d, c := a.Rel(rwy, s.Pos)
		if c*side > 0 && math.Abs(d) < bd && math.Abs(c) < 250 {
			best, bd = i, math.Abs(d)
		}
	}
	if best < 0 {
		return nil
	}
	s := a.stops[best]
	return &TaxiRoute{Hold: s.Name, Pos: s.Pos, Path: []Vec{from, s.Pos}, Loose: true}
}

// backOff moves back a holding point placed too close to the centreline.
func (a *Airfield) backOff(r *TaxiRoute, rwy string) {
	const gap = 45.0
	for len(r.Path) > 1 {
		i := len(r.Path) - 1
		_, c1 := a.Rel(rwy, r.Path[i])
		_, c0 := a.Rel(rwy, r.Path[i-1])
		if math.Abs(c1) >= gap {
			break
		}
		if math.Abs(c0) < gap {
			if len(r.Path) == 2 {
				break
			}
			r.Path, r.Legs = r.Path[:i], r.Legs[:i-1]
			continue
		}
		t := (math.Abs(c0) - gap) / (math.Abs(c0) - math.Abs(c1))
		r.Path[i] = r.Path[i-1].Add(r.Path[i].Sub(r.Path[i-1]).Mul(t))
		break
	}
	r.Pos = r.Path[len(r.Path)-1]
}

// CutBy tells where a segment of a route, in this runway's frame, cuts the centreline of
// runway s: along is the distance from the threshold of its runway A, part the position on the
// segment, from 0 to 1. A point on the centreline counts as on its right: a route that bends
// exactly there is still seen.
func (a *Airfield) CutBy(s *Airfield, p, q Vec) (along, part float64, ok bool) {
	d1, c1 := s.Rel(s.RwyA, s.Local(a.Geo(p)))
	d2, c2 := s.Rel(s.RwyA, s.Local(a.Geo(q)))
	if (c1 >= 0) == (c2 >= 0) {
		return 0, 0, false
	}
	part = c1 / (c1 - c2)
	along = -(d1 + (d2-d1)*part)
	return along, part, along > -60 && along < s.Length+60
}

// Crossed returns the runways a route crosses, in the order the aircraft meets them, even when
// one segment crosses several.
func (a *Airfield) Crossed(path []Vec) (l []*Airfield) {
	for i := 1; i < len(path); i++ {
		at := map[*Airfield]float64{}
		var cut []*Airfield
		for _, s := range a.Strips {
			if _, part, ok := a.CutBy(s, path[i-1], path[i]); ok {
				at[s], cut = part, append(cut, s)
			}
		}
		sort.SliceStable(cut, func(i, j int) bool { return at[cut[i]] < at[cut[j]] })
		for _, s := range cut {
			if len(l) == 0 || l[len(l)-1] != s {
				l = append(l, s)
			}
		}
	}
	return
}

// HalfWidth is the half-width used for "on the runway".
func (a *Airfield) HalfWidth() float64 {
	if a.Half == 0 {
		return 40
	}
	return a.Half
}

var ReRunways = regexp.MustCompile(`runway 0?(\d{1,2}[LRC]?)\b`)
