package geo

import (
	"math"

	"ogma/internal/config"
)

type taxiNet struct {
	pos   []Vec
	adj   [][]edge
	entry []bool            // the node opens onto the runway
	other []bool            // the node is on another runway of the airfield
	side  func(Vec) float64 // signed offset from the centreline, on traced layouts
	chart bool              // layout traced from a chart: exact nodes, taxiways sometimes unnamed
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
			fee = config.Taxi.CrossDetour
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

// sameSide rules out taxiways on the other side of the runway: an aircraft beside
// the runway does not cross it to reach a taxiway.
func (n *taxiNet) sameSide(i, j int, p Vec) bool {
	c, m := n.side(p), (n.side(n.pos[i])+n.side(n.pos[j]))/2
	return math.Abs(c) < config.Taxi.AxisBand || c*m > 0
}
