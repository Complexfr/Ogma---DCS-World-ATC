package tactical

import (
	"container/heap"
	"math"
	"slices"

	"ogma/internal/config"
	"ogma/internal/domain/geo"
)

type gridNode struct {
	i    int
	cost float64
}

// routeGrid divides the area of a route into cells. Crossing a cell costs more inside a
// firing zone, and more still near the site.
type routeGrid struct {
	lo    geo.Vec
	step  float64
	w, h  int
	price []float64
}

func newRouteGrid(from, to geo.Vec, l []Sam) *routeGrid {
	pad := config.Raid.RouteMargin
	for _, s := range l {
		pad = math.Max(pad, math.Min(s.Reach*1.3, config.Raid.RouteMarginMax))
	}
	lo := geo.Vec{X: math.Min(from.X, to.X) - pad, Y: math.Min(from.Y, to.Y) - pad}
	hi := geo.Vec{X: math.Max(from.X, to.X) + pad, Y: math.Max(from.Y, to.Y) + pad}
	step := math.Max(config.Raid.RouteCell, math.Max(hi.X-lo.X, hi.Y-lo.Y)/110)
	g := &routeGrid{lo: lo, step: step, w: int((hi.X-lo.X)/step) + 1, h: int((hi.Y-lo.Y)/step) + 1}
	g.price = make([]float64, g.w*g.h)
	for i := range g.price {
		g.price[i] = 1
		for _, s := range l {
			if x := g.at(i).Sub(s.Pos).Len() / s.Reach; x < 1.12 {
				g.price[i] += 25 * (1.4 - x)
			}
		}
	}
	return g
}

// at gives the position of a cell.
func (g *routeGrid) at(i int) geo.Vec {
	return geo.Vec{X: g.lo.X + float64(i%g.w)*g.step, Y: g.lo.Y + float64(i/g.w)*g.step}
}

// index finds the cell of a position.
func (g *routeGrid) index(v geo.Vec) int {
	return int((v.Y-g.lo.Y)/g.step+0.5)*g.w + int((v.X-g.lo.X)/g.step+0.5)
}

// cheapest returns the positions of the least exposed path, both ends included.
func (g *routeGrid) cheapest(from, to geo.Vec) []geo.Vec {
	b := min(g.index(to), g.w*g.h-1)
	prev := g.explore(g.index(from), b)
	var cells []geo.Vec
	for i := b; i >= 0; i = prev[i] {
		cells = append(cells, g.at(i))
	}
	slices.Reverse(cells)
	cells[0], cells[len(cells)-1] = from, to
	return cells
}

// explore spreads from cell a until it reaches cell b, and says for each cell which one
// comes before it, -1 if none.
func (g *routeGrid) explore(a, b int) (prev []int) {
	dist, prev := make([]float64, g.w*g.h), make([]int, g.w*g.h)
	for i := range dist {
		dist[i], prev[i] = math.Inf(1), -1
	}
	dist[a] = 0
	q := &gridHeap{{a, 0}}
	for q.Len() > 0 {
		n := heap.Pop(q).(gridNode)
		if n.i == b {
			break
		}
		if n.cost > dist[n.i] {
			continue
		}
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				u, v := n.i%g.w+dx, n.i/g.w+dy
				if u < 0 || v < 0 || u >= g.w || v >= g.h || dx == 0 && dy == 0 {
					continue
				}
				j := v*g.w + u
				if c := n.cost + math.Hypot(float64(dx), float64(dy))*(g.price[n.i]+g.price[j])/2; c < dist[j] {
					dist[j], prev[j] = c, n.i
					heap.Push(q, gridNode{j, c})
				}
			}
		}
	}
	return prev
}
