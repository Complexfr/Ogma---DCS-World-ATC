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

// Crossing is a runway that a route goes onto, and its end nearest to that place.
type Crossing struct {
	Strip   *Airfield
	End     string
	In, Out Vec     // where the route enters the runway, and where it leaves it or stops
	at      float64 // the place of In on the route: 2.5 is the middle of the third segment
}

// Crossed returns the runways a route goes onto, in the order the aircraft meets them: twice the
// same one if it comes back. Leaving on the same side counts too: the aircraft is on the runway.
func (a *Airfield) Crossed(path []Vec) (l []Crossing) {
	for _, s := range a.Strips {
		l = append(l, a.crossings(s, path)...)
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].at < l[j].at })
	return l
}

// crossings looks for one runway. Where the route starts on it, there is nothing to clear.
func (a *Airfield) crossings(s *Airfield, path []Vec) (l []Crossing) {
	on, first := false, false // on the runway at the end of the last segment; since the start
	for i := 1; i < len(path); i++ {
		p, q := s.Local(a.Geo(path[i-1])), s.Local(a.Geo(path[i]))
		from, to, ok := s.stretch(p, q)
		if !ok {
			on, first = false, false
			continue
		}
		v := path[i].Sub(path[i-1])
		in, out := path[i-1].Add(v.Mul(from)), path[i-1].Add(v.Mul(to))
		first = from == 0 && (first || i == 1)
		if on && from == 0 && !first {
			l[len(l)-1].Out = out
		} else if !first {
			d, _ := s.Rel(s.RwyA, s.Local(a.Geo(in)))
			l = append(l, Crossing{s, map[bool]string{true: s.RwyB, false: s.RwyA}[-d > s.Length/2], in, out, float64(i-1) + from})
		}
		on = to == 1
		first = first && on
	}
	return l
}

// Paved tells whether a position is on the runway, or less than more metres from it.
func (a *Airfield) Paved(p Vec, more float64) bool {
	d, c := a.Rel(a.RwyA, p)
	return math.Abs(c) < config.Taxi.RunwayHalf+more && -d > -60-more && -d < a.Length+60+more
}

// stretch gives the part of a segment that is on the runway: 0 is its start, 1 its end.
func (a *Airfield) stretch(p, q Vec) (from, to float64, ok bool) {
	d0, c0 := a.Rel(a.RwyA, p)
	d1, c1 := a.Rel(a.RwyA, q)
	from, to = 0, 1
	w := config.Taxi.RunwayHalf
	for _, x := range [][4]float64{{-d0, -d1, -60, a.Length + 60}, {c0, c1, -w, w}} {
		v, low, high := x[1]-x[0], x[2], x[3]
		if v == 0 {
			if x[0] <= low || x[0] >= high {
				return 0, 0, false
			}
			continue
		}
		t, u := (low-x[0])/v, (high-x[0])/v
		from, to = max(from, min(t, u)), min(to, max(t, u))
	}
	return from, to, from < to
}

// HalfWidth is the half-width used for "on the runway".
func (a *Airfield) HalfWidth() float64 {
	if a.Half == 0 {
		return 40
	}
	return a.Half
}

var ReRunways = regexp.MustCompile(`runway 0?(\d{1,2}[LRC]?)\b`)
