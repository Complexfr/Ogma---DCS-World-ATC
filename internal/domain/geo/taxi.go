package geo

import (
	"math"
	"strings"
)

// Taxiways traced from the ground charts: one line per taxiway, in metres from the
// threshold of runway A.
type Way struct {
	Name string
	Pts  []Vec
}

type edge struct {
	to   int
	len  float64
	Name string
}

type taxiNet struct {
	pos   []Vec
	adj   [][]edge
	entry []bool            // the node opens onto the runway
	other []bool            // the node is on another runway of the airfield
	side  func(Vec) float64 // signed offset from the centreline, on traced layouts
	chart bool              // layout traced from a chart: exact nodes, taxiways sometimes unnamed
}

// TaxiRoute leads from a position to a holding point or to parking.
type TaxiRoute struct {
	Via  []string // taxiways to follow, without the holding point's own
	Hold string
	Pos  Vec // holding point
	Lost float64
	Path []Vec
	// Loose: holding point known, path unknown (Path goes straight).
	Loose bool
	Legs  []edge // each segment from Path[i] to Path[i+1]
}

const (
	holdGap   = 90.0  // distance between the runway centreline and the holding point
	Backtrack = 450.0 // lost runway length from which a backtrack is announced
)

func buildNet(ways []Way, a *Airfield) *taxiNet {
	if len(ways) == 0 {
		return nil
	}
	n := &taxiNet{}
	node := func(p Vec) int {
		for i, q := range n.pos {
			if q.Sub(p).Len() < 25 {
				return i
			}
		}
		n.pos, n.adj = append(n.pos, p), append(n.adj, nil)
		_, c := a.Rel(a.RwyA, p)
		d, _ := a.Rel(a.RwyA, p)
		n.entry = append(n.entry, math.Abs(c) < 80 && -d > -80 && -d < a.Length+80)
		return len(n.pos) - 1
	}
	for _, w := range ways {
		for _, p := range w.Pts {
			node(p)
		}
	}
	for _, w := range ways {
		for i := 1; i < len(w.Pts); i++ {
			// A node lying on this segment splits it in two.
			p, q := w.Pts[i-1], w.Pts[i]
			type cut struct {
				t float64
				n int
			}
			cuts := []cut{{0, node(p)}, {1, node(q)}}
			for k, x := range n.pos {
				if t, d := Project(p, q, x); d < 25 && t > 0 && t < 1 && k != cuts[0].n && k != cuts[1].n {
					cuts = append(cuts, cut{t, k})
				}
			}
			for a := range cuts {
				for b := a + 1; b < len(cuts); b++ {
					if cuts[b].t < cuts[a].t {
						cuts[a], cuts[b] = cuts[b], cuts[a]
					}
				}
			}
			for k := 1; k < len(cuts); k++ {
				f, t := cuts[k-1].n, cuts[k].n
				if f == t {
					continue
				}
				l := n.pos[f].Sub(n.pos[t]).Len()
				n.adj[f] = append(n.adj[f], edge{t, l, w.Name})
				n.adj[t] = append(n.adj[t], edge{f, l, w.Name})
			}
		}
	}
	return n
}

// Project gives the relative position and the distance from a point to a segment.
func Project(p, q, x Vec) (t, d float64) {
	v := q.Sub(p)
	l := v.Dot(v)
	if l == 0 {
		return 0, x.Sub(p).Len()
	}
	t = Clamp(x.Sub(p).Dot(v)/l, 0, 1)
	return t, x.Sub(p.Add(v.Mul(t))).Len()
}

// near finds the segment closest to a position.
func (n *taxiNet) near(p Vec) (from int, e edge, t, dist float64) {
	dist = math.Inf(1)
	for i, l := range n.adj {
		for _, x := range l {
			if n.side != nil && !n.sameSide(i, x.to, p) {
				continue
			}
			if u, d := Project(n.pos[i], n.pos[x.to], p); d < dist {
				from, e, t, dist = i, x, u, d
			}
		}
	}
	return
}

// paths computes the shortest paths, without crossing the runway unless through is set.
func (n *taxiNet) paths(p Vec, through bool) (cost []float64, prev []int, by []edge, start Vec, first edge, ok bool) {
	from, e, t, d := n.near(p)
	if d > 400 {
		return
	}
	start, first = n.pos[from].Add(n.pos[e.to].Sub(n.pos[from]).Mul(t)), e
	cost, prev, by = make([]float64, len(n.pos)), make([]int, len(n.pos)), make([]edge, len(n.pos))
	done := make([]bool, len(n.pos))
	for i := range cost {
		cost[i], prev[i] = math.Inf(1), -1
	}
	cost[from], by[from] = t*e.len, edge{from, t * e.len, e.Name}
	cost[e.to], by[e.to] = (1-t)*e.len, edge{e.to, (1 - t) * e.len, e.Name}
	for {
		b := -1
		for i := range cost {
			if !done[i] && !math.IsInf(cost[i], 1) && (b < 0 || cost[i] < cost[b]) {
				b = i
			}
		}
		if b < 0 {
			return cost, prev, by, start, first, true
		}
		done[b] = true
		if n.entry[b] && !through {
			continue
		}
		fee := 0.0
		if n.entry[b] || n.other != nil && n.other[b] {
			fee = crossFee
		}
		for _, x := range n.adj[b] {
			if c := cost[b] + x.len + fee; c < cost[x.to] {
				cost[x.to], prev[x.to], by[x.to] = c, b, x
			}
		}
	}
}

func (n *taxiNet) trace(prev []int, by []edge, start Vec, to int) (path []Vec, legs []edge) {
	for i := to; i >= 0; i = prev[i] {
		path, legs = append([]Vec{n.pos[i]}, path...), append([]edge{by[i]}, legs...)
	}
	return append([]Vec{start}, path...), legs
}

// names summarises the segments: a taxiway is only named if it is really followed.
func names(legs []edge) (l []string) {
	for i := 0; i < len(legs); {
		j, d := i, 0.0
		for ; j < len(legs) && legs[j].Name == legs[i].Name; j++ {
			d += legs[j].len
		}
		if n := legs[i].Name; n != "" && (d >= 45 || j == len(legs)) && (len(l) == 0 || l[len(l)-1] != n) {
			l = append(l, n)
		}
		i = j
	}
	return
}

// Route picks the runway entry and the path. Backtracking is costly: the aircraft
// occupies the runway the whole time.
//
// A traced layout may be incomplete near a threshold: if DCS has a holding point
// there, it takes precedence over a long backtrack.
func (a *Airfield) Route(from Vec, rwy string) *TaxiRoute {
	r := a.route(from, rwy)
	if a.net == nil || !a.net.chart || r != nil && r.Lost < Backtrack {
		return r
	}
	if s := a.signHold(from, rwy); s != nil {
		return s
	}
	if len(a.stops) == 0 { // nothing says the backtrack is necessary
		return nil
	}
	return r
}

func (a *Airfield) route(from Vec, rwy string) *TaxiRoute {
	if a.net == nil {
		return nil
	}
	cost, prev, by, start, _, ok := a.net.paths(from, false)
	if !ok {
		return nil
	}
	best, bc, lost := -1, math.Inf(1), 0.0
	for i, e := range a.net.entry {
		if !e || math.IsInf(cost[i], 1) {
			continue
		}
		d, _ := a.Rel(rwy, a.net.pos[i])
		l := math.Max(0, -d-150)
		if c := cost[i] + 3*l; c < bc {
			best, bc, lost = i, c, l
		}
	}
	if best < 0 {
		return nil
	}
	r := &TaxiRoute{Lost: lost}
	r.Path, r.Legs = a.net.trace(prev, by, start, best)
	// The holding point is on the last segment, before the runway.
	r.Pos = r.Path[0]
	stop, signed := a.chartHold(r)
	for i := len(r.Path) - 1; i > 0 && !signed; i-- {
		_, c1 := a.Rel(rwy, r.Path[i])
		_, c0 := a.Rel(rwy, r.Path[i-1])
		if math.Abs(c0) >= holdGap {
			t := (math.Abs(c0) - holdGap) / math.Max(1, math.Abs(c0)-math.Abs(c1))
			r.Pos = r.Path[i-1].Add(r.Path[i].Sub(r.Path[i-1]).Mul(Clamp(t, 0, 1)))
			r.Path, r.Legs = append(append([]Vec{}, r.Path[:i]...), r.Pos), r.Legs[:i]
			break
		}
	}
	if a.net.chart {
		a.backOff(r, rwy)
	}
	l := names(r.Legs)
	if a.net.chart {
		if _, c := a.Rel(rwy, r.Pos); math.Abs(c) < a.HalfWidth()+10 {
			return nil
		}
		for _, s := range a.Crossed(r.Path) {
			if s == a { // the requested runway itself: general instruction
				return nil
			}
		}
		// The charts do not name every taxiway.
		if r.Hold = stop.Name; len(l) > 0 && (l[len(l)-1] == r.Hold || r.Hold == "" && r.Legs[len(r.Legs)-1].Name != "") {
			r.Hold, l = l[len(l)-1], l[:len(l)-1]
		}
		if r.Via = l; len(l) > 5 {
			r.Via = l[len(l)-5:]
		}
		return r
	}
	if len(l) == 0 {
		return nil
	}
	r.Hold, r.Via = l[len(l)-1], l[:len(l)-1]
	return r
}

// RouteTo leads to a parking spot.
func (a *Airfield) RouteTo(from, to Vec) *TaxiRoute {
	if a.net == nil {
		return nil
	}
	cost, prev, by, start, _, ok := a.net.paths(from, a.net.chart)
	f, e, t, d := a.net.near(to)
	if !ok || d > 400 {
		return nil
	}
	end, rest := f, t*e.len
	if cost[e.to]+(1-t)*e.len < cost[f]+rest {
		end, rest = e.to, (1-t)*e.len
	}
	if math.IsInf(cost[end], 1) {
		return nil
	}
	r := &TaxiRoute{}
	r.Path, r.Legs = a.net.trace(prev, by, start, end)
	r.Path = append(r.Path, a.net.pos[f].Add(a.net.pos[e.to].Sub(a.net.pos[f]).Mul(t)))
	r.Legs = append(r.Legs, edge{e.to, rest, e.Name})
	r.Via = names(r.Legs)
	return r
}

// HoldText names the holding point of the route, when a sign names it.
func (r *TaxiRoute) HoldText(rwy string) string {
	if r.Hold == "" {
		return "holding point runway " + rwy
	}
	return "holding point " + r.Hold + ", runway " + rwy
}

func List(l []string) string {
	if len(l) < 2 {
		return strings.Join(l, "")
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}
