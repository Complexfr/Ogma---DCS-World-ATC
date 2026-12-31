package main

import (
	"fmt"
	"math"
	"strings"
	"time"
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
	name string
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
	legs  []edge // each segment from Path[i] to Path[i+1]
}

const (
	holdGap   = 90.0  // distance between the runway centreline and the holding point
	backtrack = 450.0 // lost runway length from which a backtrack is announced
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
				if t, d := project(p, q, x); d < 25 && t > 0 && t < 1 && k != cuts[0].n && k != cuts[1].n {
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

// project gives the relative position and the distance from a point to a segment.
func project(p, q, x Vec) (t, d float64) {
	v := q.Sub(p)
	l := v.Dot(v)
	if l == 0 {
		return 0, x.Sub(p).Len()
	}
	t = clamp(x.Sub(p).Dot(v)/l, 0, 1)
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
			if u, d := project(n.pos[i], n.pos[x.to], p); d < dist {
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
	cost[from], by[from] = t*e.len, edge{from, t * e.len, e.name}
	cost[e.to], by[e.to] = (1-t)*e.len, edge{e.to, (1 - t) * e.len, e.name}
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
		for ; j < len(legs) && legs[j].name == legs[i].name; j++ {
			d += legs[j].len
		}
		if n := legs[i].name; n != "" && (d >= 45 || j == len(legs)) && (len(l) == 0 || l[len(l)-1] != n) {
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
	if a.net == nil || !a.net.chart || r != nil && r.Lost < backtrack {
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
	r.Path, r.legs = a.net.trace(prev, by, start, best)
	// The holding point is on the last segment, before the runway.
	r.Pos = r.Path[0]
	stop, signed := a.chartHold(r)
	for i := len(r.Path) - 1; i > 0 && !signed; i-- {
		_, c1 := a.Rel(rwy, r.Path[i])
		_, c0 := a.Rel(rwy, r.Path[i-1])
		if math.Abs(c0) >= holdGap {
			t := (math.Abs(c0) - holdGap) / math.Max(1, math.Abs(c0)-math.Abs(c1))
			r.Pos = r.Path[i-1].Add(r.Path[i].Sub(r.Path[i-1]).Mul(clamp(t, 0, 1)))
			r.Path, r.legs = append(append([]Vec{}, r.Path[:i]...), r.Pos), r.legs[:i]
			break
		}
	}
	if a.net.chart {
		a.backOff(r, rwy)
	}
	l := names(r.legs)
	if a.net.chart {
		if _, c := a.Rel(rwy, r.Pos); math.Abs(c) < a.halfWidth()+10 {
			return nil
		}
		for _, s := range a.crossed(r.Path) {
			if s == a { // the requested runway itself: general instruction
				return nil
			}
		}
		// The charts do not name every taxiway.
		if r.Hold = stop.Name; len(l) > 0 && (l[len(l)-1] == r.Hold || r.Hold == "" && r.legs[len(r.legs)-1].name != "") {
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
	r.Path, r.legs = a.net.trace(prev, by, start, end)
	r.Path = append(r.Path, a.net.pos[f].Add(a.net.pos[e.to].Sub(a.net.pos[f]).Mul(t)))
	r.legs = append(r.legs, edge{e.to, rest, e.name})
	r.Via = names(r.legs)
	return r
}

// holdText names the holding point of the route, when a sign names it.
func (r *TaxiRoute) holdText(rwy string) string {
	if r.Hold == "" {
		return "holding point runway " + rwy
	}
	return "holding point " + r.Hold + ", runway " + rwy
}

func list(l []string) string {
	if len(l) < 2 {
		return strings.Join(l, "")
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}

// ---- Controller side -----------------------------------------------------

func (e *Engine) holdPos(p *Pilot, rwy string) Vec {
	if p.hold != nil && p.holdRwy == rwy {
		return p.hold.Pos
	}
	return e.F.HoldPos(rwy)
}

// taxiRoute picks the holding point from the position and writes the instruction.
func (e *Engine) taxiRoute(p *Pilot) string {
	p.hold, p.holdRwy, p.cross = nil, p.Rwy, nil
	o := e.track(p)
	if o == nil || o.onRunway(e.F) {
		return e.F.HoldText(p.Rwy)
	}
	if p.stand == nil {
		s := o.Pos
		p.stand = &s
	}
	r := e.F.Route(o.Pos, p.Rwy)
	if r == nil {
		return e.F.HoldText(p.Rwy)
	}
	p.hold = r
	s := r.holdText(p.Rwy)
	if len(r.Via) > 0 {
		s += ", via " + list(r.Via)
	}
	if r.Lost > backtrack {
		s += ", expect backtrack"
	}
	return s + e.crossText(p, append([]Vec{o.Pos}, r.Path...))
}

// parkRoute writes the return to the starting spot, or to the apron.
func (e *Engine) parkRoute(p *Pilot) string {
	o := e.track(p)
	if o == nil {
		return ""
	}
	to := e.F.Parking
	if p.stand != nil {
		to = *p.stand
	}
	p.cross = nil
	r := e.F.RouteTo(o.Pos, to)
	if r == nil {
		return ""
	}
	via := ""
	if len(r.Via) > 0 {
		via = " via " + list(r.Via)
	}
	if o.onRunway(e.F) {
		return via
	}
	return via + e.crossText(p, append([]Vec{o.Pos}, r.Path...))
}

// direct guides a pilot lost on the ground step by step.
func (e *Engine) direct(p *Pilot) {
	o := e.track(p)
	if o == nil || !o.Ground {
		e.say(p, "", "", "unable, I do not have you on the ground")
		return
	}
	var r *TaxiRoute
	goal := "parking"
	if p.Phase == phTaxi || p.Phase == phHold {
		r, goal = e.F.Route(o.Pos, p.dep(e)), "holding point runway "+p.dep(e)
	} else if p.Phase == phStart || p.Phase == phNew && !p.landed {
		e.say(p, "", "", "request taxi first")
		return
	} else {
		to := e.F.Parking
		if p.stand != nil {
			to = *p.stand
		}
		r = e.F.RouteTo(o.Pos, to)
	}
	if r == nil || r.Loose {
		to := e.holdPos(p, p.dep(e))
		if goal == "parking" {
			to = e.F.Parking
		}
		v := to.Sub(o.Pos)
		if v.Len() < 75 {
			e.say(p, "", "", "you are at the %s", goal)
			return
		}
		e.say(p, "", "", "%s is %d metres away, heading %s", goal, round(v.Len(), 50), e.mag(v.Hdg()))
		return
	}
	e.say(p, "", "", "%s", e.stepText(o, r, goal))
}

// stepText describes the next manoeuvre of a ground route.
func (e *Engine) stepText(o *Track, r *TaxiRoute, goal string) string {
	total := r.Path[0].Sub(o.Pos).Len()
	for i := 1; i < len(r.Path); i++ {
		total += r.Path[i].Sub(r.Path[i-1]).Len()
	}
	if total < 60 {
		return "you are at the " + goal
	}
	turn := func(from, to float64) string {
		switch a := angDiff(to, from); {
		case math.Abs(a) > 150:
			return "turn around"
		case a > 25:
			return "turn right"
		case a < -25:
			return "turn left"
		}
		return "continue"
	}
	on := func(n string) string {
		if n == "" {
			return ""
		}
		return " on " + n
	}
	i := 1
	for i < len(r.Path)-1 && r.Path[i].Sub(o.Pos).Len() < 30 {
		i++
	}
	hdg := r.Path[i].Sub(o.Pos).Hdg()
	s := ""
	if o.GS > 3 { // when stopped, the aircraft's heading is not known
		s = turn(o.Trk, hdg) + on(r.legs[i-1].name)
	} else {
		s = "taxi heading " + e.mag(hdg) + on(r.legs[i-1].name)
	}
	d := r.Path[i].Sub(o.Pos).Len()
	for ; i < len(r.Path)-1; i++ {
		a, b := r.Path[i].Sub(r.Path[i-1]).Hdg(), r.Path[i+1].Sub(r.Path[i]).Hdg()
		if t := turn(a, b); t != "continue" || r.legs[i].name != r.legs[i-1].name && r.legs[i].name != "" {
			return fmt.Sprintf("%s, in %d metres %s%s", s, max(50, round(d, 50)), t, on(r.legs[i].name))
		}
		d += r.Path[i+1].Sub(r.Path[i]).Len()
	}
	return fmt.Sprintf("%s, %s in %d metres", s, goal, max(50, round(d, 50)))
}

// strayed warns a pilot who is moving away from the route given.
func (e *Engine) strayed(p *Pilot, o *Track) {
	if p.hold == nil || p.hold.Loose || p.Phase != phTaxi || !o.Ground || o.GS < 8 || o.onRunway(e.F) || e.Now().Sub(p.lastAt) < 20*time.Second {
		return
	}
	off := math.Inf(1)
	for i := 1; i < len(p.hold.Path); i++ {
		_, d := project(p.hold.Path[i-1], p.hold.Path[i], o.Pos)
		off = math.Min(off, d)
	}
	if off < 200 {
		p.strayAt = time.Time{}
		return
	}
	if p.strayAt.IsZero() {
		p.strayAt = e.Now()
	}
	if e.Now().Sub(p.strayAt) < 8*time.Second || !e.once(p, "stray", 90*time.Second) {
		return
	}
	if r := e.F.Route(o.Pos, p.Rwy); r != nil && !r.Loose {
		p.hold = r
		e.say(p, "taxi", p.Rwy, "you are off your taxi route, %s", e.stepText(o, r, "holding point runway "+p.Rwy))
	}
}
