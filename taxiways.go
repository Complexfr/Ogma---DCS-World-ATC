package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"time"
)

// Taxi charts outside the Caucasus: DCS guide lines, signs and holding points,
// surveyed from sivar2311's maps (CC BY 4.0). Facts only: no drawing is reused.
//
//go:embed assets/taxiways.json.gz
var chartsGz []byte

// Maps without a surveyed chart: taxiways from OpenStreetMap (ODbL licence), taken
// from Overture Maps and kept only where the DCS runway and parking spots fall in
// the same place. The file stays separate, under its own licence.
//
//go:embed assets/taxiways-osm.json.gz
var osmGz []byte

// chart is an airfield's chart, in metres around O.
type chart struct {
	M, N string
	O    [2]float64
	P    []float64 // nodes: x, y
	V    []string  // taxiway names; the first is empty
	E    []int     // segments: node, node, name
	H    [][4]any  // holding points: taxiway, x, y, runway
	osm  bool
}

func readCharts(b []byte) (l []*chart) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	if err := json.NewDecoder(z).Decode(&l); err != nil {
		panic(err)
	}
	return
}

var charts = func() map[string]*chart {
	m := map[string]*chart{}
	for _, c := range readCharts(osmGz) {
		c.osm = true
		m[c.M+"|"+c.N] = c
	}
	for _, c := range readCharts(chartsGz) { // a survey made in DCS takes precedence
		m[c.M+"|"+c.N] = c
	}
	return m
}()

// Stop is a holding point marked by a sign in DCS.
type Stop struct {
	Name string
	Pos  Vec
}

const (
	rwyBand  = 27.0  // half-width used for "on the centreline" in these charts
	crossFee = 500.0 // detour accepted to avoid crossing a runway
)

// inBand tells whether a point is on the runway, extensions included.
func (a *Airfield) inBand(p Vec) bool {
	d, c := a.Rel(a.RwyA, p)
	return math.Abs(c) < rwyBand && d < 90 && -d < a.Length+90
}

// useChart sets up the airfield's taxi chart in this runway's frame.
func (a *Airfield) useChart(strips []*Airfield) {
	c := charts[a.Map+"|"+a.Name]
	if c == nil {
		return
	}
	if !c.osm {
		a.half = 30 // the thresholds come from DCS
	}
	b := &Airfield{Lat: c.O[0], Lon: c.O[1]}
	at := func(x, y float64) Vec { return a.Local(b.Geo(Vec{x, y})) }
	n := &taxiNet{chart: true, side: func(p Vec) float64 { _, c := a.Rel(a.RwyA, p); return c }}
	for i := 0; i+1 < len(c.P); i += 2 {
		p := at(c.P[i], c.P[i+1])
		n.pos, n.adj = append(n.pos, p), append(n.adj, nil)
		n.entry = append(n.entry, a.inBand(p))
		x := false
		for _, s := range strips {
			x = x || s != a && s.inBand(s.Local(a.Geo(p)))
		}
		n.other = append(n.other, x)
	}
	for i := 0; i+2 < len(c.E); i += 3 {
		f, t, s := c.E[i], c.E[i+1], c.V[c.E[i+2]]
		l := n.pos[f].Sub(n.pos[t]).Len()
		n.adj[f] = append(n.adj[f], edge{t, l, s})
		n.adj[t] = append(n.adj[t], edge{f, l, s})
	}
	a.net, a.stops = n, nil
	for _, h := range c.H {
		p := at(h[1].(float64), h[2].(float64))
		// The sign belongs to the nearest runway.
		mine, best := false, 250.0
		for _, s := range strips {
			d, x := s.Rel(s.RwyA, s.Local(a.Geo(p)))
			if x = math.Abs(x); x < best && d < 150 && -d < s.Length+150 {
				mine, best = s == a, x
			}
		}
		if mine && best > rwyBand {
			a.stops = append(a.stops, Stop{h[0].(string), p})
		}
	}
	// Default holding point of each threshold: the nearest to the threshold, on the parking side.
	_, side := a.Rel(a.RwyA, a.Parking)
	for i, rwy := range []string{a.RwyA, a.RwyB} {
		best := 700.0
		for _, s := range a.stops {
			d, x := a.Rel(rwy, s.Pos)
			_, xa := a.Rel(a.RwyA, s.Pos)
			w := math.Abs(d) + map[bool]float64{true: 0, false: 250}[xa*side > 0] + map[bool]float64{true: 0, false: 60}[s.Name != ""]
			if w < best && math.Abs(x) < 250 {
				best, a.holdPos[i], a.holdName[i] = w, s.Pos, s.Name
			}
		}
	}
}

// chartHold puts the holding point of a route on the DCS sign.
func (a *Airfield) chartHold(r *TaxiRoute) (Stop, bool) {
	for i := len(r.Path) - 1; i > 0; i-- {
		best, bd, bt := -1, 35.0, 0.0
		for k, s := range a.stops {
			if t, d := project(r.Path[i-1], r.Path[i], s.Pos); d < bd {
				best, bd, bt = k, d, t
			}
		}
		if best >= 0 {
			p := r.Path[i-1].Add(r.Path[i].Sub(r.Path[i-1]).Mul(bt))
			r.Path, r.legs = append(append([]Vec{}, r.Path[:i]...), p), r.legs[:i]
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

// sameSide rules out taxiways on the other side of the runway: an aircraft beside
// the runway does not cross it to reach a taxiway.
func (n *taxiNet) sameSide(i, j int, p Vec) bool {
	c, m := n.side(p), (n.side(n.pos[i])+n.side(n.pos[j]))/2
	return math.Abs(c) < rwyBand || c*m > 0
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
			r.Path, r.legs = r.Path[:i], r.legs[:i-1]
			continue
		}
		t := (math.Abs(c0) - gap) / (math.Abs(c0) - math.Abs(c1))
		r.Path[i] = r.Path[i-1].Add(r.Path[i].Sub(r.Path[i-1]).Mul(t))
		break
	}
	r.Pos = r.Path[len(r.Path)-1]
}

// crossed returns the runways a route crosses, in order.
func (a *Airfield) crossed(path []Vec) (l []*Airfield) {
	for i := 1; i < len(path); i++ {
		for _, s := range a.Strips {
			p, q := s.Local(a.Geo(path[i-1])), s.Local(a.Geo(path[i]))
			d1, c1 := s.Rel(s.RwyA, p)
			d2, c2 := s.Rel(s.RwyA, q)
			if c1*c2 >= 0 || len(l) > 0 && l[len(l)-1] == s {
				continue
			}
			if d := d1 + (d2-d1)*c1/(c1-c2); d < 60 && -d < s.Length+60 {
				l = append(l, s)
			}
		}
	}
	return
}

// ---- Runway crossing -------------------------------------------------------

// crossName names the runway to cross by the end nearest the crossing: the same
// name from the first instruction to the last.
func (e *Engine) crossName(p *Pilot, s *Airfield) string {
	for i := 1; i < len(p.crossPath); i++ {
		d1, c1 := s.Rel(s.RwyA, s.Local(e.F.Geo(p.crossPath[i-1])))
		d2, c2 := s.Rel(s.RwyA, s.Local(e.F.Geo(p.crossPath[i])))
		if c1*c2 < 0 {
			if d := d1 + (d2-d1)*c1/(c1-c2); d < 60 && -d < s.Length+60 {
				if -d > s.Length/2 {
					return s.RwyB
				}
				return s.RwyA
			}
		}
	}
	return s.RwyA
}

// crossText announces the first runway not to be crossed without clearance.
func (e *Engine) crossText(p *Pilot, path []Vec) string {
	p.cross, p.crossed, p.crossPath = e.F.crossed(path), false, path
	if len(p.cross) == 0 {
		return ""
	}
	return ", hold short runway " + e.crossName(p, p.cross[0])
}

// stripBusy tells who prevents crossing a runway.
func (e *Engine) stripBusy(p *Pilot, s *Airfield) string {
	for _, t := range e.others(p) {
		x := *t
		x.Pos = s.Local(e.F.Geo(t.Pos))
		if x.onRunway(s) && x.GS > 5 {
			return spokenType(t.Type) + " on the runway"
		}
		for _, r := range []string{s.RwyA, s.RwyB} {
			if l, d := x.Leg(s, r); l == "final" && d < 3*nm {
				return finalText(&x, d)
			}
		}
	}
	if s == e.F {
		if t := e.holder(); t != nil && t.ID != p.ID {
			return spokenType(t.Type) + " on the runway"
		}
	}
	return ""
}

// crossing clears or refuses the crossing when nearing the runway.
func (e *Engine) crossing(p *Pilot, o *Track) {
	if len(p.cross) == 0 || !o.Ground {
		return
	}
	if !p.crossed && p.hold != nil && !p.hold.Loose && o.Pos.Sub(p.hold.Pos).Len() < 120 {
		p.cross = nil // reached the holding point: nothing left to cross
		return
	}
	s := p.cross[0]
	pos := s.Local(e.F.Geo(o.Pos))
	d, c := s.Rel(s.RwyA, pos)
	if p.crossed { // cleared: the runway is behind as soon as you move away from it on the other side
		if c*p.crossSide < 0 && math.Abs(c) > 50 {
			p.cross, p.crossed = p.cross[1:], false
			if len(p.cross) > 0 {
				rw := e.crossName(p, p.cross[0])
				e.say(p, "hold", rw, "hold short runway %s", rw)
			}
		}
		return
	}
	if math.Abs(c) > 190 || d > 200 || -d > s.Length+200 {
		return
	}
	rw := e.crossName(p, s)
	if why := e.stripBusy(p, s); why != "" {
		if e.once(p, "cross"+rw, 45*time.Second) {
			e.say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		}
		return
	}
	p.crossed, p.crossSide = true, c
	e.say(p, "hold", rw, "cross runway %s", rw)
}

// stillCrossing: "ready" while a runway is still to be crossed before the holding
// point. Crossing first, line-up next.
func (e *Engine) stillCrossing(p *Pilot) bool {
	o := e.track(p)
	if len(p.cross) == 0 || o == nil || o.onRunway(e.F) || p.hold != nil && o.Pos.Sub(p.hold.Pos).Len() < 120 {
		return false
	}
	s := p.cross[0]
	rw := e.crossName(p, s)
	if why := e.stripBusy(p, s); why != "" && !p.crossed {
		e.say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		return true
	}
	if !p.crossed {
		_, c := s.Rel(s.RwyA, s.Local(e.F.Geo(o.Pos)))
		p.crossed, p.crossSide = true, c
	}
	e.say(p, "hold", rw, "cross runway %s, report ready at the holding point", rw)
	return true
}

// askCross answers "request cross runway" when the route crosses one.
func (e *Engine) askCross(p *Pilot, rwy string) bool {
	o := e.track(p)
	if len(p.cross) == 0 || o == nil || rwy != "" && !strings.EqualFold(p.cross[0].Runway(rwy), p.cross[0].RwyA) && p.cross[0].Runway(rwy) == "" {
		return false
	}
	s := p.cross[0]
	rw := e.crossName(p, s)
	if why := e.stripBusy(p, s); why != "" && !p.crossed {
		e.say(p, "hold", rw, "hold short runway %s, traffic %s", rw, why)
		return true
	}
	if !p.crossed {
		_, c := s.Rel(s.RwyA, s.Local(e.F.Geo(o.Pos)))
		p.crossed, p.crossSide = true, c
	}
	e.say(p, "hold", rw, "cross runway %s", rw)
	return true
}

// halfWidth is the half-width used for "on the runway".
func (a *Airfield) halfWidth() float64 {
	if a.half == 0 {
		return 40
	}
	return a.half
}

var reRunways = regexp.MustCompile(`runway 0?(\d{1,2}[LRC]?)\b`)

// alsoRunway: the instruction last also mentioned runway rwy, to hold short of or
// to cross. Both ends of a runway count as the same.
func (e *Engine) alsoRunway(last, rwy, main string) bool {
	if rwy == "" || main == "" || rwy == main || !strings.Contains(last, "hold short") && !strings.Contains(last, "cross runway") {
		return false
	}
	bare := func(s string) string { return strings.TrimLeft(strings.TrimRight(s, "LRC"), "0") }
	for _, m := range reRunways.FindAllStringSubmatch(last, -1) {
		if bare(m[1]) == bare(rwy) {
			return true
		}
		if s := e.F.stripOf(m[1]); s != nil && s != e.F && s.Runway(rwy) != "" {
			return true
		}
	}
	return false
}
